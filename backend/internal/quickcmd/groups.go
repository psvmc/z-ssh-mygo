package quickcmd

import (
	"database/sql"
	"strings"
	"time"
	"unicode/utf8"

	"z-ssh-mygo/backend/internal/database"
)

const maxGroupNameRunes = 10

// Group 常用指令分组（仅一级）
type Group struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func ensureGroupSchema(db *sql.DB) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS quick_command_groups (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			created_at TEXT NOT NULL
		)
	`); err != nil {
		return err
	}
	return migrateCommandGroupID(db)
}

func migrateCommandGroupID(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(quick_commands)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	hasGroupID := false
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "group_id" {
			hasGroupID = true
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !hasGroupID {
		if _, err := db.Exec(
			`ALTER TABLE quick_commands ADD COLUMN group_id INTEGER NOT NULL DEFAULT 0`,
		); err != nil {
			return err
		}
	}
	return assignOrphanCommandsToDefaultGroup(db)
}

func assignOrphanCommandsToDefaultGroup(db *sql.DB) error {
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM quick_command_groups`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		now := time.Now().Format(time.RFC3339)
		res, err := db.Exec(
			`INSERT INTO quick_command_groups (name, created_at) VALUES (?, ?)`,
			"默认", now,
		)
		if err != nil {
			return err
		}
		defaultID, _ := res.LastInsertId()
		_, err = db.Exec(
			`UPDATE quick_commands SET group_id = ? WHERE group_id IS NULL OR group_id = 0`,
			defaultID,
		)
		return err
	}

	var defaultID int64
	if err := db.QueryRow(
		`SELECT id FROM quick_command_groups ORDER BY id ASC LIMIT 1`,
	).Scan(&defaultID); err != nil {
		return err
	}
	_, err := db.Exec(
		`UPDATE quick_commands SET group_id = ? WHERE group_id IS NULL OR group_id = 0`,
		defaultID,
	)
	return err
}

func ListGroups() ([]Group, error) {
	rows, err := database.DB().Query(
		`SELECT id, name FROM quick_command_groups ORDER BY id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []Group
	for rows.Next() {
		var g Group
		if err := rows.Scan(&g.ID, &g.Name); err != nil {
			continue
		}
		list = append(list, g)
	}
	if list == nil {
		list = []Group{}
	}
	return list, nil
}

func normalizeGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errEmptyField
	}
	if utf8.RuneCountInString(name) > maxGroupNameRunes {
		return "", errGroupNameLong
	}
	return name, nil
}

func CreateGroup(name string) (*Group, error) {
	var err error
	name, err = normalizeGroupName(name)
	if err != nil {
		return nil, err
	}
	res, err := database.DB().Exec(
		`INSERT INTO quick_command_groups (name, created_at) VALUES (?, ?)`,
		name, time.Now().Format(time.RFC3339),
	)
	if err != nil {
		return nil, err
	}
	id, _ := res.LastInsertId()
	return &Group{ID: id, Name: name}, nil
}

func UpdateGroup(id int64, name string) error {
	var err error
	name, err = normalizeGroupName(name)
	if err != nil {
		return err
	}
	if id <= 0 {
		return errEmptyField
	}
	_, err = database.DB().Exec(
		`UPDATE quick_command_groups SET name = ? WHERE id = ?`,
		name, id,
	)
	return err
}

func DeleteGroup(id int64) error {
	if id <= 0 {
		return errEmptyField
	}
	db := database.DB()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM quick_commands WHERE group_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM quick_command_groups WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func groupExists(id int64) (bool, error) {
	var n int
	err := database.DB().QueryRow(
		`SELECT COUNT(*) FROM quick_command_groups WHERE id = ?`, id,
	).Scan(&n)
	return n > 0, err
}
