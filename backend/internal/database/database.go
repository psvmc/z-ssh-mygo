package database

import (
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	_ "modernc.org/sqlite"
)

const dbFileName = "servers.db"

var db *sql.DB
var dataDir string

// DataDir 返回当前使用的数据目录（Init 之后可用）
func DataDir() string {
	if dataDir != "" {
		return dataDir
	}
	return resolveDataDir()
}

func resolveDataDir() string {
	if dir := strings.TrimSpace(os.Getenv("ZLINK_DATA_DIR")); dir != "" {
		return dir
	}

	exePath, exeDir := executableDir()
	cwdData := "data"
	// 开发目录或便携版：当前工作目录已有数据库时继续用（Windows 双击时 CWD 即 exe 目录）
	if !isMacAppBundle(exePath) && fileExists(filepath.Join(cwdData, dbFileName)) {
		return cwdData
	}

	userDir := defaultUserDataDir()
	var oldDir string
	if exeDir != "" {
		oldDir = filepath.Join(exeDir, "data")
	}
	return pickDataDir(userDir, oldDir, cwdData)
}

func pickDataDir(userDir, oldDir, fallback string) string {
	if userDir != "" && fileExists(filepath.Join(userDir, dbFileName)) {
		return userDir
	}
	if oldDir != "" && fileExists(filepath.Join(oldDir, dbFileName)) {
		if userDir != "" {
			if err := copyDataDir(oldDir, userDir); err == nil && fileExists(filepath.Join(userDir, dbFileName)) {
				return userDir
			}
		}
		return oldDir
	}
	if userDir != "" {
		return userDir
	}
	if oldDir != "" {
		return oldDir
	}
	return fallback
}

func defaultUserDataDir() string {
	if dir, err := os.UserConfigDir(); err == nil && dir != "" {
		return filepath.Join(dir, "ZLink")
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".zlink")
	}
	return ""
}

func executableDir() (exePath, exeDir string) {
	exe, err := os.Executable()
	if err != nil {
		return "", ""
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return exe, filepath.Dir(exe)
}

func isMacAppBundle(exePath string) bool {
	return runtime.GOOS == "darwin" && strings.Contains(filepath.ToSlash(exePath), ".app/Contents/MacOS/")
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func copyDataDir(src, dst string) error {
	if src == "" || dst == "" {
		return nil
	}
	srcAbs, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	dstAbs, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	if srcAbs == dstAbs {
		return nil
	}
	if err := os.MkdirAll(dstAbs, 0755); err != nil {
		return err
	}
	return filepath.WalkDir(srcAbs, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcAbs, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dstAbs, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0755)
		}
		return copyFile(path, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	info, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode())
	if err != nil {
		return err
	}
	defer out.Close()
	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return nil
}

// Init 初始化 SQLite 数据库
func Init() error {
	dataDir = resolveDataDir()
	if err := os.MkdirAll(dataDir, 0755); err != nil {
		return err
	}

	var err error
	db, err = sql.Open("sqlite", filepath.Join(dataDir, "servers.db"))
	if err != nil {
		return err
	}
	// 单连接 + busy_timeout，降低并发读写时的 SQLITE_BUSY
	db.SetMaxOpenConns(1)
	for _, pragma := range []string{
		"PRAGMA busy_timeout=5000",
		"PRAGMA synchronous=NORMAL",
	} {
		if _, err = db.Exec(pragma); err != nil {
			return err
		}
	}

	schema := `
	PRAGMA foreign_keys = ON;
	CREATE TABLE IF NOT EXISTS server_groups (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		parent_id INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS servers (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL,
		host TEXT NOT NULL,
		port INTEGER DEFAULT 22,
		username TEXT,
		password TEXT,
		auth_method TEXT DEFAULT 'password',
		private_key TEXT DEFAULT '',
		type TEXT DEFAULT 'ssh',
		group_id INTEGER DEFAULT 0,
		created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
		FOREIGN KEY (group_id) REFERENCES server_groups(id) ON DELETE SET NULL
	);
	CREATE TABLE IF NOT EXISTS connection_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		server_id INTEGER,
		server_name TEXT,
		host TEXT,
		type TEXT,
		status TEXT,
		message TEXT,
		connected_at DATETIME DEFAULT CURRENT_TIMESTAMP
	);
	CREATE TABLE IF NOT EXISTS quick_commands (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		group_id INTEGER NOT NULL DEFAULT 0,
		name TEXT NOT NULL,
		command TEXT NOT NULL,
		created_at TEXT NOT NULL,
		sort_order INTEGER NOT NULL DEFAULT 0
	);
	`

	_, err = db.Exec(schema)
	if err != nil {
		return err
	}
	return migrateServersSchema()
}

func migrateServersSchema() error {
	cols := []string{
		`ALTER TABLE servers ADD COLUMN auth_method TEXT DEFAULT 'password'`,
		`ALTER TABLE servers ADD COLUMN private_key TEXT DEFAULT ''`,
	}
	for _, stmt := range cols {
		if _, err := db.Exec(stmt); err != nil {
			if !strings.Contains(err.Error(), "duplicate column") {
				return err
			}
		}
	}
	return nil
}

// DB 返回数据库连接
func DB() *sql.DB {
	return db
}

// Close 关闭数据库
func Close() error {
	if db != nil {
		return db.Close()
	}
	return nil
}
