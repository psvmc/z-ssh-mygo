package connlog

import (
	"log"

	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/models"
)

// List 查询连接日志
func List(serverID int64) ([]models.ConnectionLog, error) {
	query := "SELECT id, server_id, server_name, host, type, status, message, connected_at FROM connection_logs"
	args := []interface{}{}

	if serverID > 0 {
		query += " WHERE server_id = ?"
		args = append(args, serverID)
	}
	query += " ORDER BY connected_at DESC LIMIT 100"

	rows, err := database.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var logs []models.ConnectionLog
	for rows.Next() {
		var l models.ConnectionLog
		if err := rows.Scan(
			&l.ID, &l.ServerID, &l.ServerName, &l.Host,
			&l.Type, &l.Status, &l.Message, &l.ConnectedAt,
		); err != nil {
			continue
		}
		logs = append(logs, l)
	}
	if logs == nil {
		logs = []models.ConnectionLog{}
	}
	return logs, nil
}

// Add 添加连接日志
func Add(serverID int64, serverName, host, connType, status, message string) {
	_, err := database.DB().Exec(
		"INSERT INTO connection_logs (server_id, server_name, host, type, status, message) VALUES (?, ?, ?, ?, ?, ?)",
		serverID, serverName, host, connType, status, message,
	)
	if err != nil {
		log.Printf("添加连接日志失败: %v", err)
	}
}

// Clear 清空连接日志
func Clear(serverID int64) error {
	if serverID > 0 {
		_, err := database.DB().Exec("DELETE FROM connection_logs WHERE server_id = ?", serverID)
		return err
	}
	_, err := database.DB().Exec("DELETE FROM connection_logs")
	return err
}
