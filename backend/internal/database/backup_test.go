package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBackupRotation(t *testing.T) {
	t.Setenv("ZLINK_DATA_DIR", t.TempDir())
	if err := Init(); err != nil {
		t.Fatal(err)
	}
	defer Close()
	for i := 0; i < 11; i++ {
		if err := Backup(); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Millisecond)
	}
	entries, e := os.ReadDir(BackupDir())
	if e != nil || len(entries) != 10 {
		t.Fatal(e, len(entries))
	}
	snap, err := sql.Open("sqlite", filepath.Join(BackupDir(), entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	defer snap.Close()
	var n int
	if err := snap.QueryRow("select count(*) from servers").Scan(&n); err != nil {
		t.Fatal(err)
	}
}
