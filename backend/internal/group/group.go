package group

import (
	"database/sql"
	"errors"
	"fmt"

	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/models"
)

const DefaultGroupName = "默认分组"

// EnsureDefault 当没有任何分组时创建默认分组
func EnsureDefault() error {
	var count int
	err := database.DB().QueryRow("SELECT COUNT(*) FROM server_groups").Scan(&count)
	if err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err = Create(DefaultGroupName, 0)
	return err
}

// DefaultID 返回默认分组 ID（优先按名称匹配，否则取最早创建的分组）
func DefaultID() (int64, error) {
	if err := EnsureDefault(); err != nil {
		return 0, err
	}
	var id int64
	err := database.DB().QueryRow(
		"SELECT id FROM server_groups WHERE name = ? ORDER BY id LIMIT 1",
		DefaultGroupName,
	).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	err = database.DB().QueryRow("SELECT id FROM server_groups ORDER BY id LIMIT 1").Scan(&id)
	if err != nil {
		return 0, err
	}
	return id, nil
}

// ResolveGroupID 未指定分组时回落到默认分组
func ResolveGroupID(groupID int64) (int64, error) {
	if groupID > 0 {
		return groupID, nil
	}
	return DefaultID()
}

// List 获取所有分组
func List() ([]models.ServerGroup, error) {
	if err := EnsureDefault(); err != nil {
		return nil, err
	}
	rows, err := database.DB().Query("SELECT id, name, parent_id FROM server_groups ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []models.ServerGroup
	for rows.Next() {
		var g models.ServerGroup
		if err := rows.Scan(&g.ID, &g.Name, &g.ParentID); err != nil {
			continue
		}
		groups = append(groups, g)
	}
	if groups == nil {
		groups = []models.ServerGroup{}
	}
	return groups, nil
}

// Create 创建分组
func Create(name string, parentID int64) (int64, error) {
	if err := validateMaxTwoLevels(0, parentID); err != nil {
		return 0, err
	}
	result, err := database.DB().Exec(
		"INSERT INTO server_groups (name, parent_id) VALUES (?, ?)",
		name, parentID,
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// Update 更新分组
func Update(id int64, name string, parentID int64) error {
	if err := database.Backup(); err != nil {
		return err
	}
	if err := validateMaxTwoLevels(id, parentID); err != nil {
		return err
	}
	_, err := database.DB().Exec(
		"UPDATE server_groups SET name=?, parent_id=? WHERE id=?",
		name, parentID, id,
	)
	return err
}

func validateMaxTwoLevels(id, parentID int64) error {
	if parentID <= 0 {
		return nil
	}
	var parentParentID int64
	err := database.DB().QueryRow(
		"SELECT IFNULL(parent_id, 0) FROM server_groups WHERE id = ?",
		parentID,
	).Scan(&parentParentID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("父分组不存在")
	}
	if err != nil {
		return err
	}
	if parentParentID > 0 {
		return fmt.Errorf("分组最多支持两层")
	}
	if id <= 0 {
		return nil
	}
	var childCount int
	if err := database.DB().QueryRow(
		"SELECT COUNT(*) FROM server_groups WHERE parent_id = ?",
		id,
	).Scan(&childCount); err != nil {
		return err
	}
	if childCount > 0 {
		return fmt.Errorf("该分组已有子分组，不能移动到二级分组下")
	}
	return nil
}

// CollectGroupIDs 返回 groupID 及其直接子分组 ID（含自身，最多两层）
func CollectGroupIDs(groupID int64) ([]int64, error) {
	if groupID <= 0 {
		return nil, nil
	}
	ids := []int64{groupID}
	rows, err := database.DB().Query(
		"SELECT id FROM server_groups WHERE parent_id = ?",
		groupID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			continue
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// Delete 删除分组
func Delete(id int64) error {
	if err := database.Backup(); err != nil {
		return err
	}
	_, err := database.DB().Exec("DELETE FROM server_groups WHERE id = ?", id)
	return err
}
