package database

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var backupMu sync.Mutex

func BackupDir() string { return filepath.Join(DataDir(), "backups") }

// Backup 在修改配置前创建 SQLite 一致性快照，包含密码和私钥，仅保存在本地。
func Backup() error {
	backupMu.Lock()
	defer backupMu.Unlock()
	dir := BackupDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".snapshot-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Close(); err != nil {
		return err
	}
	if _, err := DB().Exec("VACUUM INTO ?", tmp); err != nil {
		return fmt.Errorf("备份配置失败: %w", err)
	}
	name := "servers-" + time.Now().UTC().Format("20060102-150405.000000000") + ".db"
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		return err
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	kept := 0
	for i := len(files) - 1; i >= 0; i-- {
		v := files[i]
		if !v.Type().IsRegular() || !strings.HasPrefix(v.Name(), "servers-") || !strings.HasSuffix(v.Name(), ".db") {
			continue
		}
		if _, err := time.Parse("20060102-150405.000000000", strings.TrimSuffix(strings.TrimPrefix(v.Name(), "servers-"), ".db")); err != nil {
			continue
		}
		kept++
		if kept > 10 {
			if err := os.Remove(filepath.Join(dir, v.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}
