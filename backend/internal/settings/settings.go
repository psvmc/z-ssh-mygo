package settings

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/group"
	"z-ssh-mygo/backend/internal/quickcmd"
	"z-ssh-mygo/backend/internal/servicestat"
)

type Settings struct {
	GitRepo          string `json:"git_repo"`
	GitBranch        string `json:"git_branch"`
	GitToken         string `json:"git_token"`
	AppTheme         string `json:"app_theme"`          // light | dark
	DefaultEditor    string `json:"default_editor"`     // 可执行文件路径，空则系统默认
	DownloadDir      string `json:"download_dir"`       // 下载根目录，空则用户 Downloads/Z_SSH_ROOT
	ShowGroupServers bool   `json:"show_group_servers"` // 左侧分组树下显示服务器
}

func Init() error {
	db := database.DB()
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		)
	`)
	return err
}

func Get() (*Settings, error) {
	db := database.DB()
	s := &Settings{GitBranch: "master", AppTheme: "light"}

	rows, err := db.Query("SELECT key, value FROM settings")
	if err != nil {
		return s, err
	}
	defer rows.Close()

	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			continue
		}
		switch k {
		case "git_repo":
			s.GitRepo = v
		case "git_branch":
			s.GitBranch = v
		case "git_token":
			s.GitToken = v
		case "app_theme":
			s.AppTheme = v
		case "default_editor":
			s.DefaultEditor = v
		case "download_dir":
			s.DownloadDir = v
		case "show_group_servers":
			s.ShowGroupServers = strings.EqualFold(v, "true") || v == "1"
		}
	}
	if s.AppTheme != "dark" {
		s.AppTheme = "light"
	}
	return s, nil
}

func Save(s *Settings) error {
	if err := database.Backup(); err != nil {
		return err
	}
	db := database.DB()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	stmt, err := tx.Prepare("INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)")
	if err != nil {
		return err
	}
	defer stmt.Close()

	theme := s.AppTheme
	if theme != "dark" {
		theme = "light"
	}
	pairs := map[string]string{
		"git_repo":           s.GitRepo,
		"git_branch":         s.GitBranch,
		"git_token":          s.GitToken,
		"app_theme":          theme,
		"default_editor":     s.DefaultEditor,
		"download_dir":       s.DownloadDir,
		"show_group_servers": strconv.FormatBool(s.ShowGroupServers),
	}
	for k, v := range pairs {
		if _, err := stmt.Exec(k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetSkippedUpdateVersion 返回用户跳过的更新版本号。
func GetSkippedUpdateVersion() (string, error) {
	db := database.DB()
	var v string
	err := db.QueryRow("SELECT value FROM settings WHERE key = ?", "skipped_update_version").Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(v), nil
}

// SetSkippedUpdateVersion 持久化跳过的更新版本号。
func SetSkippedUpdateVersion(version string) error {
	db := database.DB()
	_, err := db.Exec(
		"INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)",
		"skipped_update_version",
		strings.TrimSpace(version),
	)
	return err
}

// GetComposeRoot 返回指定服务器的 Compose 根路径（serverKey 为 host:port:username）
func GetComposeRoot(serverKey string) (string, error) {
	db := database.DB()
	var v string
	err := db.QueryRow("SELECT value FROM settings WHERE key = ?", "compose_root:"+serverKey).Scan(&v)
	if err == sql.ErrNoRows {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(v), nil
}

// SetComposeRoot 持久化指定服务器的 Compose 根路径
func SetComposeRoot(serverKey, root string) error {
	db := database.DB()
	_, err := db.Exec(
		"INSERT OR REPLACE INTO settings (key, value) VALUES (?, ?)",
		"compose_root:"+serverKey,
		strings.TrimSpace(root),
	)
	return err
}

// DefaultDownloadRoot 未配置 download_dir 时的下载根目录（不含日期子目录）
func DefaultDownloadRoot() string {
	home, _ := os.UserHomeDir()
	if home == "" {
		return filepath.Join(".", "Downloads", "Z_SSH_ROOT")
	}
	return filepath.Join(home, "Downloads", "Z_SSH_ROOT")
}

// ResolveDownloadRoot 返回下载根目录：优先使用设置，否则为默认 Downloads/Z_SSH_ROOT
func ResolveDownloadRoot() string {
	s, err := Get()
	if err == nil {
		dir := strings.TrimSpace(s.DownloadDir)
		if dir != "" {
			return dir
		}
	}
	return DefaultDownloadRoot()
}

type ExportData struct {
	Groups             []GroupExport            `json:"groups"`
	Servers            []ServerExport           `json:"servers"`
	QuickCommandGroups []quickcmd.Group         `json:"quick_command_groups,omitempty"`
	QuickCommands      []quickcmd.Command       `json:"quick_commands,omitempty"`
	ServiceStats       []servicestat.ExportItem `json:"service_stats,omitempty"`
}

type GroupExport struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID int64  `json:"parent_id"`
}

type ServerExport struct {
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key,omitempty"`
	AuthMethod string `json:"auth_method,omitempty"`
	Type       string `json:"type"`
	GroupID    int64  `json:"group_id"`
}

func nullableGroupID(groupID int64) interface{} {
	if groupID <= 0 {
		return nil
	}
	return groupID
}

func ExportConfig() (*ExportData, error) {
	db := database.DB()
	data := &ExportData{}

	rows, err := db.Query("SELECT id, name, parent_id FROM server_groups ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var g GroupExport
		if err := rows.Scan(&g.ID, &g.Name, &g.ParentID); err != nil {
			continue
		}
		data.Groups = append(data.Groups, g)
	}

	srows, err := db.Query(
		`SELECT name, host, port, username, password, private_key, auth_method, type, IFNULL(group_id, 0)
		 FROM servers ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer srows.Close()
	for srows.Next() {
		var s ServerExport
		var pwd, key, auth sql.NullString
		if err := srows.Scan(
			&s.Name, &s.Host, &s.Port, &s.Username, &pwd, &key, &auth, &s.Type, &s.GroupID,
		); err != nil {
			continue
		}
		s.Password = pwd.String
		s.PrivateKey = key.String
		s.AuthMethod = auth.String
		if s.AuthMethod == "" {
			s.AuthMethod = "password"
		}
		data.Servers = append(data.Servers, s)
	}

	cmdGroups, err := quickcmd.ListGroups()
	if err != nil {
		return nil, err
	}
	data.QuickCommandGroups = cmdGroups

	cmds, err := quickcmd.List()
	if err != nil {
		return nil, err
	}
	data.QuickCommands = cmds

	stats, err := servicestat.ExportAll()
	if err != nil {
		return nil, err
	}
	data.ServiceStats = stats

	return data, nil
}

func groupIDsInExport(groups []GroupExport) map[int64]bool {
	known := make(map[int64]bool, len(groups))
	for _, g := range groups {
		if g.ID > 0 {
			known[g.ID] = true
		}
	}
	return known
}

func sortGroupsForImport(groups []GroupExport) []GroupExport {
	if len(groups) == 0 {
		return groups
	}

	var withID, withoutID []GroupExport
	for _, g := range groups {
		if g.ID > 0 {
			withID = append(withID, g)
		} else {
			withoutID = append(withoutID, g)
		}
	}

	inserted := map[int64]bool{0: true}
	sorted := make([]GroupExport, 0, len(withID))
	remaining := withID
	for len(remaining) > 0 {
		next := make([]GroupExport, 0, len(remaining))
		progressed := false
		for _, g := range remaining {
			parentOK := g.ParentID <= 0 || inserted[g.ParentID]
			if parentOK {
				sorted = append(sorted, g)
				inserted[g.ID] = true
				progressed = true
			} else {
				next = append(next, g)
			}
		}
		if !progressed {
			sorted = append(sorted, remaining...)
			break
		}
		remaining = next
	}

	return append(sorted, withoutID...)
}

func resolveParentID(parentID int64, known map[int64]bool) int64 {
	if parentID <= 0 {
		return 0
	}
	if known[parentID] {
		return parentID
	}
	return 0
}

func updateSQLiteSequence(tx *sql.Tx, table string, maxID int64) error {
	if maxID <= 0 {
		return nil
	}
	res, err := tx.Exec(`UPDATE sqlite_sequence SET seq = ? WHERE name = ?`, maxID, table)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		_, err = tx.Exec(`INSERT INTO sqlite_sequence (name, seq) VALUES (?, ?)`, table, maxID)
	}
	return err
}

func ImportConfig(data *ExportData) error {
	if err := database.Backup(); err != nil {
		return err
	}
	db := database.DB()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM servers"); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM server_groups"); err != nil {
		return err
	}

	knownGroupIDs := groupIDsInExport(data.Groups)
	idMap := make(map[int64]int64)
	var maxGroupID int64

	for _, g := range sortGroupsForImport(data.Groups) {
		parentID := resolveParentID(g.ParentID, knownGroupIDs)

		if g.ID > 0 {
			if _, err := tx.Exec(
				`INSERT INTO server_groups (id, name, parent_id) VALUES (?, ?, ?)`,
				g.ID, g.Name, parentID,
			); err != nil {
				return err
			}
			idMap[g.ID] = g.ID
			if g.ID > maxGroupID {
				maxGroupID = g.ID
			}
			continue
		}

		res, err := tx.Exec(
			`INSERT INTO server_groups (name, parent_id) VALUES (?, ?)`,
			g.Name, parentID,
		)
		if err != nil {
			return err
		}
		newID, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if newID > maxGroupID {
			maxGroupID = newID
		}
	}

	if err := updateSQLiteSequence(tx, "server_groups", maxGroupID); err != nil {
		return err
	}

	for _, s := range data.Servers {
		groupID := int64(0)
		if s.GroupID > 0 {
			if knownGroupIDs[s.GroupID] {
				groupID = s.GroupID
			} else if mapped, ok := idMap[s.GroupID]; ok {
				groupID = mapped
			}
		}
		authMethod := s.AuthMethod
		if authMethod == "" {
			authMethod = "password"
		}
		tx.Exec(
			`INSERT INTO servers (name, host, port, username, password, private_key, auth_method, type, group_id)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			s.Name, s.Host, s.Port, s.Username, s.Password, s.PrivateKey, authMethod, s.Type, nullableGroupID(groupID),
		)
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	if err := group.EnsureDefault(); err != nil {
		return err
	}

	if data.QuickCommands != nil || data.QuickCommandGroups != nil {
		if err := quickcmd.ReplaceAll(data.QuickCommandGroups, data.QuickCommands); err != nil {
			return err
		}
	}
	return servicestat.ReplaceAll(data.ServiceStats)
}

func ExportJSON() ([]byte, error) {
	data, err := ExportConfig()
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return nil, err
	}
	out := buf.Bytes()
	if n := len(out); n > 0 && out[n-1] == '\n' {
		out = out[:n-1]
	}
	return out, nil
}

// ExportFileResult 导出到本地文件的结果
type ExportFileResult struct {
	File               string `json:"file"`
	Dir                string `json:"dir"`
	Groups             int    `json:"groups"`
	Servers            int    `json:"servers"`
	QuickCommandGroups int    `json:"quick_command_groups"`
	QuickCommands      int    `json:"quick_commands"`
	ServiceStats       int    `json:"service_stats"`
}

// ExportDir 返回配置导出目录
func ExportDir() string {
	return filepath.Join(database.DataDir(), "exports")
}

// ExportConfigToFile 导出配置为 JSON 并写入 exports 目录
func ExportConfigToFile() (*ExportFileResult, error) {
	data, err := ExportConfig()
	if err != nil {
		return nil, err
	}
	raw, err := ExportJSON()
	if err != nil {
		return nil, err
	}

	exportDir, err := filepath.Abs(ExportDir())
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(exportDir, 0755); err != nil {
		return nil, err
	}

	filename := fmt.Sprintf("zlink-backup_%s.json", time.Now().Format("20060102_150405"))
	filePath := filepath.Join(exportDir, filename)
	if err := os.WriteFile(filePath, raw, 0644); err != nil {
		return nil, err
	}

	return &ExportFileResult{
		File:               filePath,
		Dir:                exportDir,
		Groups:             len(data.Groups),
		Servers:            len(data.Servers),
		QuickCommandGroups: len(data.QuickCommandGroups),
		QuickCommands:      len(data.QuickCommands),
		ServiceStats:       len(data.ServiceStats),
	}, nil
}

func ImportJSON(raw []byte) error {
	var data ExportData
	if err := json.Unmarshal(raw, &data); err != nil {
		return err
	}
	return ImportConfig(&data)
}
