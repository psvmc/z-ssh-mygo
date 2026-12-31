package server

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/group"
	"z-ssh-mygo/backend/internal/models"
)

// ErrNotFound 表示服务器记录不存在
var ErrNotFound = errors.New("服务器不存在")

func wrapQueryErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return fmt.Errorf("查询服务器失败: %w", err)
}

func normalizeAuthMethod(serverType, authMethod string) string {
	if serverType != "ssh" {
		return "password"
	}
	if authMethod == "key" {
		return "key"
	}
	return "password"
}

func nullableGroupID(groupID int64) interface{} {
	if groupID <= 0 {
		return nil
	}
	return groupID
}

const (
	serverGroupJoinSQL = `
		FROM servers s
		LEFT JOIN server_groups g ON s.group_id = g.id
		LEFT JOIN server_groups pg ON IFNULL(g.parent_id, 0) = pg.id`

	serverGroupNameSQL = `CASE
		WHEN g.id IS NULL OR IFNULL(g.name, '') = '' THEN ''
		WHEN IFNULL(g.parent_id, 0) > 0 AND IFNULL(pg.name, '') != '' THEN pg.name || '/' || g.name
		ELSE g.name
	END`

	serverGroupOrderSQL = `IFNULL(pg.name, ''), IFNULL(g.name, ''), s.name`
)

func normalizeGroupName(name string) string {
	if strings.TrimSpace(name) == "" {
		return "未分组"
	}
	return name
}

// List 查询服务器列表
func List(groupID int64, keyword string) ([]models.ServerListItem, error) {
	query := `SELECT s.id, s.name, s.host, s.port, s.username, s.type, IFNULL(s.group_id, 0), s.created_at,
		` + serverGroupNameSQL + `, IFNULL(s.auth_method,'password')
		` + serverGroupJoinSQL + ` WHERE 1=1`
	args := []interface{}{}

	if groupID > 0 {
		groupIDs, err := group.CollectGroupIDs(groupID)
		if err != nil {
			return nil, err
		}
		if len(groupIDs) == 1 {
			query += " AND s.group_id = ?"
			args = append(args, groupIDs[0])
		} else {
			placeholders := strings.Repeat("?,", len(groupIDs))
			placeholders = placeholders[:len(placeholders)-1]
			query += " AND s.group_id IN (" + placeholders + ")"
			for _, id := range groupIDs {
				args = append(args, id)
			}
		}
	}
	if keyword != "" {
		query += " AND (s.name LIKE ? OR s.host LIKE ?)"
		kw := "%" + keyword + "%"
		args = append(args, kw, kw)
	}
	query += " ORDER BY " + serverGroupOrderSQL

	rows, err := database.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.ServerListItem
	for rows.Next() {
		var r models.ServerListItem
		if err := rows.Scan(
			&r.ID, &r.Name, &r.Host, &r.Port, &r.Username, &r.Type,
			&r.GroupID, &r.CreatedAt, &r.GroupName, &r.AuthMethod,
		); err != nil {
			continue
		}
		list = append(list, r)
	}
	if list == nil {
		list = []models.ServerListItem{}
	}
	return list, nil
}

// GetByID 查询服务器详情（含凭据，用于编辑）
func GetByID(id int64) (models.Server, error) {
	var s models.Server
	var pwd, key, auth sql.NullString
	err := database.DB().QueryRow(
		`SELECT id,name,host,port,username,password,private_key,auth_method,type,IFNULL(group_id, 0)
		 FROM servers WHERE id=?`, id,
	).Scan(
		&s.ID, &s.Name, &s.Host, &s.Port, &s.Username, &pwd, &key, &auth, &s.Type, &s.GroupID,
	)
	if err != nil {
		return s, wrapQueryErr(err)
	}
	s.Password = pwd.String
	s.PrivateKey = key.String
	s.AuthMethod = auth.String
	if s.AuthMethod == "" {
		s.AuthMethod = "password"
	}
	return s, nil
}

// GetByIDAndType 按 ID 与协议类型查询（含凭据，用于连接）
func GetByIDAndType(id int64, serverType string) (models.Server, error) {
	var s models.Server
	var pwd, key, auth sql.NullString
	err := database.DB().QueryRow(
		`SELECT id,name,host,port,username,password,private_key,auth_method,type
		 FROM servers WHERE id=? AND type=?`,
		id, serverType,
	).Scan(
		&s.ID, &s.Name, &s.Host, &s.Port, &s.Username, &pwd, &key, &auth, &s.Type,
	)
	if err != nil {
		return s, wrapQueryErr(err)
	}
	s.Password = pwd.String
	s.PrivateKey = key.String
	s.AuthMethod = auth.String
	if s.AuthMethod == "" {
		s.AuthMethod = "password"
	}
	return s, nil
}

// GetSSHByID 查询 SSH 服务器（含凭据）
func GetSSHByID(id int64) (models.Server, error) {
	return GetByIDAndType(id, "ssh")
}

// GetRDPByID 查询 RDP 服务器（含密码）
func GetRDPByID(id int64) (models.Server, error) {
	return GetByIDAndType(id, "rdp")
}

// GetStatusTarget 查询用于状态检测的服务器（含分组名）
func GetStatusTarget(id int64) (models.ServerStatusTarget, error) {
	var target models.ServerStatusTarget
	err := database.DB().QueryRow(
		`SELECT s.id, s.name, s.host, s.port, s.type, `+serverGroupNameSQL+serverGroupJoinSQL+` WHERE s.id=?`,
		id,
	).Scan(&target.ID, &target.Name, &target.Host, &target.Port, &target.Type, &target.GroupName)
	if err != nil {
		return target, wrapQueryErr(err)
	}
	target.GroupName = normalizeGroupName(target.GroupName)
	return target, nil
}

// ListStatusTargets 查询所有用于状态检测的服务器（含分组名）
func ListStatusTargets() ([]models.ServerStatusTarget, error) {
	rows, err := database.DB().Query(
		`SELECT s.id, s.name, s.host, s.port, s.type, ` + serverGroupNameSQL + serverGroupJoinSQL + ` ORDER BY ` + serverGroupOrderSQL,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.ServerStatusTarget
	for rows.Next() {
		var target models.ServerStatusTarget
		if err := rows.Scan(
			&target.ID, &target.Name, &target.Host, &target.Port, &target.Type, &target.GroupName,
		); err != nil {
			continue
		}
		target.GroupName = normalizeGroupName(target.GroupName)
		list = append(list, target)
	}
	if list == nil {
		list = []models.ServerStatusTarget{}
	}
	return list, nil
}

// GetForStatus 查询用于状态检测的服务器
func GetForStatus(id int64) (models.Server, error) {
	var s models.Server
	err := database.DB().QueryRow(
		"SELECT id,name,host,port,type FROM servers WHERE id=?",
		id,
	).Scan(&s.ID, &s.Name, &s.Host, &s.Port, &s.Type)
	if err != nil {
		return s, wrapQueryErr(err)
	}
	return s, nil
}

// ListForStatus 查询所有用于状态检测的服务器
func ListForStatus() ([]models.Server, error) {
	rows, err := database.DB().Query("SELECT id, name, host, port, type FROM servers")
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.Server
	for rows.Next() {
		var s models.Server
		if err := rows.Scan(&s.ID, &s.Name, &s.Host, &s.Port, &s.Type); err != nil {
			continue
		}
		list = append(list, s)
	}
	return list, nil
}

func mergeCredentials(id int64, authMethod, password, privateKey string) (string, string, error) {
	existing, err := GetByID(id)
	if err != nil {
		return password, privateKey, err
	}
	if authMethod == "key" {
		if strings.TrimSpace(privateKey) == "" {
			privateKey = existing.PrivateKey
		}
		return "", privateKey, nil
	}
	if strings.TrimSpace(password) == "" {
		password = existing.Password
	}
	return password, "", nil
}

// Create 添加服务器
func Create(name, host string, port int, username, password, privateKey, authMethod, serverType string, groupID int64) (int64, error) {
	if port <= 0 {
		port = 22
	}
	authMethod = normalizeAuthMethod(serverType, authMethod)
	if authMethod == "key" {
		password = ""
	} else {
		privateKey = ""
	}
	result, err := database.DB().Exec(
		`INSERT INTO servers (name,host,port,username,password,private_key,auth_method,type,group_id)
		 VALUES (?,?,?,?,?,?,?,?,?)`,
		name, host, port, username, password, privateKey, authMethod, serverType, nullableGroupID(groupID),
	)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// Update 更新服务器
func Update(id int64, name, host string, port int, username, password, privateKey, authMethod, serverType string, groupID int64) error {
	if err := database.Backup(); err != nil {
		return err
	}
	authMethod = normalizeAuthMethod(serverType, authMethod)
	password, privateKey, err := mergeCredentials(id, authMethod, password, privateKey)
	if err != nil {
		return err
	}
	if authMethod == "key" {
		password = ""
	} else {
		privateKey = ""
	}
	_, err = database.DB().Exec(
		`UPDATE servers SET name=?,host=?,port=?,username=?,password=?,private_key=?,auth_method=?,type=?,group_id=?
		 WHERE id=?`,
		name, host, port, username, password, privateKey, authMethod, serverType, nullableGroupID(groupID), id,
	)
	return err
}

// Delete 删除服务器
func Delete(id int64) error {
	if err := database.Backup(); err != nil {
		return err
	}
	_, err := database.DB().Exec("DELETE FROM servers WHERE id = ?", id)
	return err
}

// ListExportByIDs 按 ID 列表查询导出数据（含凭据）
func ListExportByIDs(ids []int64) ([]models.ServerExportItem, error) {
	if len(ids) == 0 {
		return []models.ServerExportItem{}, nil
	}

	placeholders := strings.Repeat("?,", len(ids))
	placeholders = placeholders[:len(placeholders)-1]
	query := `SELECT s.id, ` + serverGroupNameSQL + `, s.name, s.type, s.host, s.port, s.username,
		IFNULL(s.auth_method,'password'), IFNULL(s.password,''), IFNULL(s.private_key,'')
		` + serverGroupJoinSQL + `
		WHERE s.id IN (` + placeholders + `) ORDER BY ` + serverGroupOrderSQL

	args := make([]interface{}, len(ids))
	for i, id := range ids {
		args[i] = id
	}

	rows, err := database.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []models.ServerExportItem
	for rows.Next() {
		var item models.ServerExportItem
		if err := rows.Scan(
			&item.ID, &item.GroupName, &item.Name, &item.Type, &item.Host, &item.Port,
			&item.Username, &item.AuthMethod, &item.Password, &item.PrivateKey,
		); err != nil {
			continue
		}
		item.GroupName = normalizeGroupName(item.GroupName)
		list = append(list, item)
	}
	if list == nil {
		list = []models.ServerExportItem{}
	}
	return list, nil
}

// ListForExport 导出用全量查询
func ListForExport() (*sql.Rows, error) {
	return database.DB().Query(
		`SELECT name, host, port, username, password, private_key, auth_method, type, IFNULL(group_id, 0)
		 FROM servers ORDER BY name`,
	)
}

// Clone 复制服务器
func Clone(id int64) (int64, error) {
	var s models.Server
	var pwd, key, auth sql.NullString
	err := database.DB().QueryRow(
		`SELECT name, host, port, username, password, private_key, auth_method, type, IFNULL(group_id, 0)
		 FROM servers WHERE id=?`, id,
	).Scan(&s.Name, &s.Host, &s.Port, &s.Username, &pwd, &key, &auth, &s.Type, &s.GroupID)
	if err != nil {
		return 0, wrapQueryErr(err)
	}
	s.Password = pwd.String
	s.PrivateKey = key.String
	s.AuthMethod = auth.String
	if s.AuthMethod == "" {
		s.AuthMethod = "password"
	}

	s.Name = s.Name + "_new"
	return Create(s.Name, s.Host, s.Port, s.Username, s.Password, s.PrivateKey, s.AuthMethod, s.Type, s.GroupID)
}
