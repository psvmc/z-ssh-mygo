package database

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPickDataDir_PrefersExistingUserDir(t *testing.T) {
	userDir := t.TempDir()
	oldDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(userDir, dbFileName), []byte("user"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, dbFileName), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	got := pickDataDir(userDir, oldDir, "data")
	if got != userDir {
		t.Fatalf("got %s, want user dir %s", got, userDir)
	}
}

func TestPickDataDir_MigratesOldExeData(t *testing.T) {
	userDir := t.TempDir()
	oldDir := t.TempDir()
	payload := []byte("legacy-db")
	if err := os.WriteFile(filepath.Join(oldDir, dbFileName), payload, 0644); err != nil {
		t.Fatal(err)
	}
	syncDir := filepath.Join(oldDir, "git-sync")
	if err := os.MkdirAll(syncDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(syncDir, "note.txt"), []byte("ok"), 0644); err != nil {
		t.Fatal(err)
	}

	got := pickDataDir(userDir, oldDir, "data")
	if got != userDir {
		t.Fatalf("got %s, want migrated user dir %s", got, userDir)
	}
	copied, err := os.ReadFile(filepath.Join(userDir, dbFileName))
	if err != nil {
		t.Fatal(err)
	}
	if string(copied) != string(payload) {
		t.Fatalf("migrated db = %q, want %q", copied, payload)
	}
	if _, err := os.Stat(filepath.Join(userDir, "git-sync", "note.txt")); err != nil {
		t.Fatalf("git-sync not migrated: %v", err)
	}
}

func TestPickDataDir_KeepsOldIfUserDirEmptyAndCopyNotNeeded(t *testing.T) {
	oldDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(oldDir, dbFileName), []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	got := pickDataDir("", oldDir, "data")
	if got != oldDir {
		t.Fatalf("got %s, want old dir %s", got, oldDir)
	}
}

func TestResolveDataDir_EnvOverride(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ZLINK_DATA_DIR", dir)
	got := resolveDataDir()
	if got != dir {
		t.Fatalf("got %s, want %s", got, dir)
	}
}

func TestDefaultUserDataDir_ContainsZLink(t *testing.T) {
	dir := defaultUserDataDir()
	if dir == "" {
		t.Fatal("empty user data dir")
	}
	if filepath.Base(dir) != "ZLink" && filepath.Base(dir) != ".zlink" {
		t.Fatalf("unexpected user data dir: %s", dir)
	}
}
