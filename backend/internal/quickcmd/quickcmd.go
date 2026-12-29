package quickcmd

import (
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"z-ssh-mygo/backend/internal/database"
)

const maxCommandNameRunes = 30

// Command 常用指令
type Command struct {
	ID        int64  `json:"id"`
	GroupID   int64  `json:"group_id"`
	Name      string `json:"name"`
	Command   string `json:"command"`
	SortOrder int    `json:"sort_order"`
}

func Init() error {
	db := database.DB()
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS quick_commands (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			group_id INTEGER NOT NULL DEFAULT 0,
			name TEXT NOT NULL,
			command TEXT NOT NULL,
			created_at TEXT NOT NULL,
			sort_order INTEGER NOT NULL DEFAULT 0
		)
	`); err != nil {
		return err
	}
	if err := migrateQuickCommandsSchema(db); err != nil {
		return err
	}
	if err := ensureGroupSchema(db); err != nil {
		return err
	}
	if err := migrateSortOrderColumn(db); err != nil {
		return err
	}
	return nil
}

func migrateQuickCommandsSchema(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(quick_commands)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	hasCreatedAt := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "created_at" {
			hasCreatedAt = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if hasCreatedAt {
		return nil
	}

	now := time.Now().Format(time.RFC3339)
	if _, err := db.Exec(
		`ALTER TABLE quick_commands ADD COLUMN created_at TEXT NOT NULL DEFAULT ''`,
	); err != nil {
		return err
	}
	_, err = db.Exec(
		`UPDATE quick_commands SET created_at = ? WHERE created_at = '' OR created_at IS NULL`,
		now,
	)
	return err
}

func migrateSortOrderColumn(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(quick_commands)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	hasSortOrder := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "sort_order" {
			hasSortOrder = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if hasSortOrder {
		return nil
	}

	if _, err := db.Exec(
		`ALTER TABLE quick_commands ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0`,
	); err != nil {
		return err
	}

	cmdRows, err := db.Query(
		`SELECT id, group_id FROM quick_commands ORDER BY group_id ASC, id ASC`,
	)
	if err != nil {
		return err
	}
	defer cmdRows.Close()

	groupOrder := make(map[int64]int)
	for cmdRows.Next() {
		var id, groupID int64
		if err := cmdRows.Scan(&id, &groupID); err != nil {
			continue
		}
		order := groupOrder[groupID]
		if _, err := db.Exec(
			`UPDATE quick_commands SET sort_order = ? WHERE id = ?`,
			order, id,
		); err != nil {
			return err
		}
		groupOrder[groupID] = order + 1
	}
	return cmdRows.Err()
}

func List() ([]Command, error) {
	rows, err := database.DB().Query(
		`SELECT id, group_id, name, command, sort_order FROM quick_commands ORDER BY sort_order ASC, id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Command
	for rows.Next() {
		var c Command
		if err := rows.Scan(&c.ID, &c.GroupID, &c.Name, &c.Command, &c.SortOrder); err != nil {
			continue
		}
		list = append(list, c)
	}
	if list == nil {
		list = []Command{}
	}
	return list, nil
}

func normalizeCommandName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errEmptyField
	}
	if utf8.RuneCountInString(name) > maxCommandNameRunes {
		return "", errCommandNameLong
	}
	return name, nil
}

func Create(groupID int64, name, command string) (*Command, error) {
	var err error
	name, err = normalizeCommandName(name)
	if err != nil {
		return nil, err
	}
	command = strings.TrimSpace(command)
	if groupID <= 0 || command == "" {
		return nil, errEmptyField
	}
	ok, err := groupExists(groupID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errGroupNotFound
	}
	sortOrder, err := nextSortOrder(groupID)
	if err != nil {
		return nil, err
	}
	res, err := database.DB().Exec(
		`INSERT INTO quick_commands (group_id, name, command, created_at, sort_order) VALUES (?, ?, ?, ?, ?)`,
		groupID, name, command, time.Now().Format(time.RFC3339), sortOrder,
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Command{ID: id, GroupID: groupID, Name: name, Command: command, SortOrder: sortOrder}, nil
}

func Update(id, groupID int64, name, command string) error {
	var err error
	name, err = normalizeCommandName(name)
	if err != nil {
		return err
	}
	command = strings.TrimSpace(command)
	if id <= 0 || groupID <= 0 || command == "" {
		return errEmptyField
	}
	ok, err := groupExists(groupID)
	if err != nil {
		return err
	}
	if !ok {
		return errGroupNotFound
	}
	_, err = database.DB().Exec(
		`UPDATE quick_commands SET group_id = ?, name = ?, command = ? WHERE id = ?`,
		groupID, name, command, id,
	)
	return err
}

func nextSortOrder(groupID int64) (int, error) {
	var maxOrder sql.NullInt64
	err := database.DB().QueryRow(
		`SELECT MAX(sort_order) FROM quick_commands WHERE group_id = ?`,
		groupID,
	).Scan(&maxOrder)
	if err != nil {
		return 0, err
	}
	if maxOrder.Valid {
		return int(maxOrder.Int64) + 1, nil
	}
	return 0, nil
}

// ReorderInGroup 按 ids 顺序更新分组内指令排序
func ReorderInGroup(groupID int64, ids []int64) error {
	if groupID <= 0 {
		return errEmptyField
	}
	ok, err := groupExists(groupID)
	if err != nil {
		return err
	}
	if !ok {
		return errGroupNotFound
	}
	if len(ids) == 0 {
		return nil
	}

	tx, err := database.DB().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	for i, id := range ids {
		if id <= 0 {
			return errEmptyField
		}
		res, err := tx.Exec(
			`UPDATE quick_commands SET sort_order = ? WHERE id = ? AND group_id = ?`,
			i, id, groupID,
		)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			return errEmptyField
		}
	}
	return tx.Commit()
}

func Delete(id int64) error {
	if id <= 0 {
		return errEmptyField
	}
	_, err := database.DB().Exec(`DELETE FROM quick_commands WHERE id = ?`, id)
	return err
}

// ReplaceAll 用于 Git 拉取导入，groups/cmds 均为 nil 表示不更新常用指令
func ReplaceAll(groups []Group, cmds []Command) error {
	if groups == nil && cmds == nil {
		return nil
	}
	db := database.DB()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM quick_commands`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM quick_command_groups`); err != nil {
		return err
	}

	groupIDMap := make(map[int64]int64)
	now := time.Now().Format(time.RFC3339)

	if len(groups) == 0 && len(cmds) > 0 {
		res, err := tx.Exec(
			`INSERT INTO quick_command_groups (name, created_at) VALUES (?, ?)`,
			"默认", now,
		)
		if err != nil {
			return err
		}
		defaultID, _ := res.LastInsertId()
		groupIDMap[0] = defaultID
	} else {
		for _, g := range groups {
			name := strings.TrimSpace(g.Name)
			if name == "" {
				continue
			}
			res, err := tx.Exec(
				`INSERT INTO quick_command_groups (name, created_at) VALUES (?, ?)`,
				name, now,
			)
			if err != nil {
				return err
			}
			newID, _ := res.LastInsertId()
			groupIDMap[g.ID] = newID
		}
	}

	if len(groupIDMap) == 0 {
		return tx.Commit()
	}

	stmt, err := tx.Prepare(
		`INSERT INTO quick_commands (group_id, name, command, created_at, sort_order) VALUES (?, ?, ?, ?, ?)`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()

	groupOrder := make(map[int64]int)
	for _, c := range cmds {
		name := strings.TrimSpace(c.Name)
		cmd := strings.TrimSpace(c.Command)
		if name == "" || cmd == "" {
			continue
		}
		groupID := groupIDMap[c.GroupID]
		if groupID == 0 {
			for _, mapped := range groupIDMap {
				groupID = mapped
				break
			}
		}
		if groupID == 0 {
			continue
		}
		sortOrder := c.SortOrder
		if sortOrder <= 0 {
			sortOrder = groupOrder[groupID]
		}
		groupOrder[groupID] = sortOrder + 1
		if _, err := stmt.Exec(groupID, name, cmd, now, sortOrder); err != nil {
			return err
		}
	}
	return tx.Commit()
}
