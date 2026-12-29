package batch

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"z-ssh-mygo/backend/internal/database"
)

// ExportResult 导出结果
type ExportResult struct {
	Success bool   `json:"success"`
	File    string `json:"file"`
	Count   int    `json:"count"`
}

// ImportResult 导入结果
type ImportResult struct {
	Success  bool `json:"success"`
	Imported int  `json:"imported"`
}

func nullableGroupID(groupID int64) interface{} {
	if groupID <= 0 {
		return nil
	}
	return groupID
}

// ExportServers 导出服务器为 CSV
func ExportServers() (*ExportResult, error) {
	rows, err := database.DB().Query(
		`SELECT name, host, port, username, password, private_key, auth_method, type, IFNULL(group_id, 0)
		 FROM servers ORDER BY name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	exportDir := filepath.Join(database.DataDir(), "exports")
	if err := os.MkdirAll(exportDir, 0755); err != nil {
		return nil, err
	}

	filename := filepath.Join(exportDir, fmt.Sprintf("servers_%s.csv", time.Now().Format("20060102_150405")))
	file, err := os.Create(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	writer.Write([]string{"name", "host", "port", "username", "password", "private_key", "auth_method", "type", "group_id"})

	count := 0
	for rows.Next() {
		var name, host, username, password, privateKey, authMethod, serverType string
		var port int
		var groupID int64
		if err := rows.Scan(&name, &host, &port, &username, &password, &privateKey, &authMethod, &serverType, &groupID); err != nil {
			continue
		}
		writer.Write([]string{
			name, host, strconv.Itoa(port), username, password, privateKey, authMethod, serverType,
			strconv.FormatInt(groupID, 10),
		})
		count++
	}

	return &ExportResult{Success: true, File: filename, Count: count}, nil
}

// ImportFromPath 从 CSV 文件路径导入
func ImportFromPath(filePath string) (*ImportResult, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("打开文件失败: %v", err)
	}
	defer file.Close()

	records, err := csv.NewReader(file).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("读取CSV失败: %v", err)
	}
	return ImportRecords(records)
}

// ImportRecords 从 CSV 记录导入
func ImportRecords(records [][]string) (*ImportResult, error) {
	if len(records) < 2 {
		return nil, fmt.Errorf("CSV文件为空或格式错误")
	}

	tx, err := database.DB().Begin()
	if err != nil {
		return nil, err
	}

	stmt, err := tx.Prepare(
		`INSERT INTO servers (name, host, port, username, password, private_key, auth_method, type, group_id)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
	)
	if err != nil {
		tx.Rollback()
		return nil, err
	}
	defer stmt.Close()

	imported := 0
	for _, record := range records[1:] {
		if len(record) < 6 {
			continue
		}
		port, _ := strconv.Atoi(record[2])
		if port <= 0 {
			port = 22
		}
		password := record[4]
		privateKey := ""
		authMethod := "password"
		serverType := record[5]
		groupIdx := 6
		if len(record) >= 9 {
			privateKey = record[5]
			authMethod = record[6]
			if authMethod == "" {
				authMethod = "password"
			}
			serverType = record[7]
			groupIdx = 8
		}
		groupID, _ := strconv.ParseInt(record[groupIdx], 10, 64)
		_, err := stmt.Exec(record[0], record[1], port, record[3], password, privateKey, authMethod, serverType, nullableGroupID(groupID))
		if err != nil {
			continue
		}
		imported++
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &ImportResult{Success: true, Imported: imported}, nil
}
