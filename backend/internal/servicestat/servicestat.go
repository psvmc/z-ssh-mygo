package servicestat

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"z-ssh-mygo/backend/internal/database"
)

// ServiceStat 服务统计项（按服务器归属）
type ServiceStat struct {
	ID        int64  `json:"id"`
	ServerID  int64  `json:"server_id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	Remark    string `json:"remark"`
	CreatedAt string `json:"created_at"`
}

// ExportItem Git 同步导出项（通过服务器标识关联，避免 ID 变化）
type ExportItem struct {
	ServerName string `json:"server_name"`
	ServerHost string `json:"server_host"`
	ServerPort int    `json:"server_port"`
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	Remark     string `json:"remark"`
}

func ensureSchema() error {
	db := database.DB()
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS service_stats (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			server_id INTEGER NOT NULL DEFAULT 0,
			name TEXT NOT NULL,
			host TEXT NOT NULL,
			port INTEGER NOT NULL DEFAULT 22,
			username TEXT DEFAULT '',
			password TEXT DEFAULT '',
			remark TEXT DEFAULT '',
			created_at TEXT NOT NULL
		);
	`); err != nil {
		return err
	}
	return migrateServerIDColumn(db)
}

func migrateServerIDColumn(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(service_stats)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	hasServerID := false
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if name == "server_id" {
			hasServerID = true
			break
		}
	}
	if hasServerID {
		return rows.Err()
	}
	_, err = db.Exec(`ALTER TABLE service_stats ADD COLUMN server_id INTEGER NOT NULL DEFAULT 0`)
	return err
}

func validateInput(serverID int64, name, host string, port int) error {
	if serverID <= 0 {
		return fmt.Errorf("无效的服务器")
	}
	name = strings.TrimSpace(name)
	host = strings.TrimSpace(host)
	if name == "" {
		return fmt.Errorf("服务名不能为空")
	}
	if host == "" {
		return fmt.Errorf("HOST 不能为空")
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("端口须在 1-65535 之间")
	}
	return nil
}

func scanItem(rows *sql.Rows) (ServiceStat, error) {
	var item ServiceStat
	err := rows.Scan(
		&item.ID, &item.ServerID, &item.Name, &item.Host, &item.Port,
		&item.Username, &item.Password, &item.Remark, &item.CreatedAt,
	)
	return item, err
}

// ListByServer 返回指定服务器下的服务统计项
func ListByServer(serverID int64) ([]ServiceStat, error) {
	if err := ensureSchema(); err != nil {
		return nil, err
	}
	if serverID <= 0 {
		return nil, fmt.Errorf("无效的服务器")
	}
	rows, err := database.DB().Query(
		`SELECT id, server_id, name, host, port, username, password, remark, created_at
		 FROM service_stats WHERE server_id = ? ORDER BY id DESC`,
		serverID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]ServiceStat, 0)
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// ExportAll 导出全部服务统计（含服务器标识，供 Git 同步）
func ExportAll() ([]ExportItem, error) {
	if err := ensureSchema(); err != nil {
		return nil, err
	}
	rows, err := database.DB().Query(`
		SELECT s.name, s.host, s.port, ss.name, ss.host, ss.port,
		       ss.username, ss.password, ss.remark
		FROM service_stats ss
		JOIN servers s ON s.id = ss.server_id
		ORDER BY ss.server_id ASC, ss.id ASC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]ExportItem, 0)
	for rows.Next() {
		var item ExportItem
		if err := rows.Scan(
			&item.ServerName, &item.ServerHost, &item.ServerPort,
			&item.Name, &item.Host, &item.Port,
			&item.Username, &item.Password, &item.Remark,
		); err != nil {
			return nil, err
		}
		list = append(list, item)
	}
	return list, rows.Err()
}

// Create 新增服务统计项
func Create(serverID int64, name, host string, port int, username, password, remark string) (*ServiceStat, error) {
	if err := ensureSchema(); err != nil {
		return nil, err
	}
	if err := validateInput(serverID, name, host, port); err != nil {
		return nil, err
	}
	if err := ensureServerExists(serverID); err != nil {
		return nil, err
	}
	now := time.Now().Format(time.RFC3339)
	res, err := database.DB().Exec(
		`INSERT INTO service_stats (server_id, name, host, port, username, password, remark, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		serverID,
		strings.TrimSpace(name),
		strings.TrimSpace(host),
		port,
		strings.TrimSpace(username),
		password,
		strings.TrimSpace(remark),
		now,
	)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &ServiceStat{
		ID:        id,
		ServerID:  serverID,
		Name:      strings.TrimSpace(name),
		Host:      strings.TrimSpace(host),
		Port:      port,
		Username:  strings.TrimSpace(username),
		Password:  password,
		Remark:    strings.TrimSpace(remark),
		CreatedAt: now,
	}, nil
}

// Update 更新服务统计项
func Update(id, serverID int64, name, host string, port int, username, password, remark string) error {
	if err := ensureSchema(); err != nil {
		return err
	}
	if id <= 0 {
		return fmt.Errorf("无效 ID")
	}
	if err := validateInput(serverID, name, host, port); err != nil {
		return err
	}
	res, err := database.DB().Exec(
		`UPDATE service_stats
		 SET name = ?, host = ?, port = ?, username = ?, password = ?, remark = ?
		 WHERE id = ? AND server_id = ?`,
		strings.TrimSpace(name),
		strings.TrimSpace(host),
		port,
		strings.TrimSpace(username),
		password,
		strings.TrimSpace(remark),
		id,
		serverID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("记录不存在")
	}
	return nil
}

// Delete 删除服务统计项
func Delete(id, serverID int64) error {
	if err := ensureSchema(); err != nil {
		return err
	}
	if id <= 0 || serverID <= 0 {
		return fmt.Errorf("无效 ID")
	}
	res, err := database.DB().Exec(
		`DELETE FROM service_stats WHERE id = ? AND server_id = ?`,
		id, serverID,
	)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("记录不存在")
	}
	return nil
}

func ensureServerExists(serverID int64) error {
	var n int
	err := database.DB().QueryRow(`SELECT COUNT(*) FROM servers WHERE id = ?`, serverID).Scan(&n)
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("服务器不存在")
	}
	return nil
}

type serverIDResolver struct {
	exact    map[string]int64
	hostPort map[string]int64
}

func serverRefKey(serverName, serverHost string, serverPort int) string {
	return fmt.Sprintf("%s\x00%s\x00%d", strings.TrimSpace(serverName), strings.TrimSpace(serverHost), serverPort)
}

func loadServerIDResolver() (*serverIDResolver, error) {
	rows, err := database.DB().Query(`SELECT id, name, host, port FROM servers ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	resolver := &serverIDResolver{
		exact:    make(map[string]int64),
		hostPort: make(map[string]int64),
	}
	for rows.Next() {
		var id int64
		var name, host string
		var port int
		if err := rows.Scan(&id, &name, &host, &port); err != nil {
			return nil, err
		}
		if port <= 0 {
			port = 22
		}
		resolver.exact[serverRefKey(name, host, port)] = id
		hostPortKey := serverRefKey("", host, port)
		if _, exists := resolver.hostPort[hostPortKey]; !exists {
			resolver.hostPort[hostPortKey] = id
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return resolver, nil
}

func (r *serverIDResolver) resolve(serverName, serverHost string, serverPort int) (int64, error) {
	serverName = strings.TrimSpace(serverName)
	serverHost = strings.TrimSpace(serverHost)
	if serverHost == "" {
		return 0, fmt.Errorf("服务统计缺少服务器 HOST")
	}
	if serverPort <= 0 {
		serverPort = 22
	}

	if id, ok := r.exact[serverRefKey(serverName, serverHost, serverPort)]; ok {
		return id, nil
	}

	if id, ok := r.hostPort[serverRefKey("", serverHost, serverPort)]; ok {
		return id, nil
	}
	return 0, fmt.Errorf("未找到匹配服务器: %s (%s:%d)", serverName, serverHost, serverPort)
}

// ReplaceAll 用于 Git 拉取导入；items 为 nil 表示不更新
func ReplaceAll(items []ExportItem) error {
	if items == nil {
		return nil
	}
	if err := ensureSchema(); err != nil {
		return err
	}
	resolver, err := loadServerIDResolver()
	if err != nil {
		return err
	}

	db := database.DB()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`DELETE FROM service_stats`); err != nil {
		return err
	}

	now := time.Now().Format(time.RFC3339)
	stmt, err := tx.Prepare(
		`INSERT INTO service_stats (server_id, name, host, port, username, password, remark, created_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		return err
	}
	defer stmt.Close()

	for _, item := range items {
		serverID, err := resolver.resolve(item.ServerName, item.ServerHost, item.ServerPort)
		if err != nil {
			continue
		}
		name := strings.TrimSpace(item.Name)
		host := strings.TrimSpace(item.Host)
		if name == "" || host == "" {
			continue
		}
		port := item.Port
		if port <= 0 {
			port = 22
		}
		if _, err := stmt.Exec(
			serverID, name, host, port,
			strings.TrimSpace(item.Username), item.Password,
			strings.TrimSpace(item.Remark), now,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}
