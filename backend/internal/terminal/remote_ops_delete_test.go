package terminal

import (
	"fmt"
	"os"
	"testing"
	"time"
)

type fakeFileInfo struct {
	name  string
	isDir bool
	mode  os.FileMode
}

func (f fakeFileInfo) Name() string       { return f.name }
func (f fakeFileInfo) Size() int64        { return 0 }
func (f fakeFileInfo) Mode() os.FileMode  { return f.mode }
func (f fakeFileInfo) ModTime() time.Time { return time.Time{} }
func (f fakeFileInfo) IsDir() bool        { return f.isDir }
func (f fakeFileInfo) Sys() any           { return nil }

func TestBuildDeleteRemoteCommand(t *testing.T) {
	fileCmd := buildDeleteRemoteCommand("/data/app.log", fakeFileInfo{isDir: false})
	if fileCmd != "rm -f '/data/app.log'" {
		t.Fatalf("file cmd = %q", fileCmd)
	}

	dirCmd := buildDeleteRemoteCommand("/data/app", fakeFileInfo{isDir: true, mode: os.ModeDir})
	if dirCmd != "rm -rf '/data/app'" {
		t.Fatalf("dir cmd = %q", dirCmd)
	}
}

func TestBuildDeleteRemoteCommandSymlinkUsesFileDelete(t *testing.T) {
	// Symlink entries must not use rm -rf even when pointing at a directory.
	info := fakeFileInfo{
		isDir: false,
		mode:  os.ModeSymlink,
	}
	cmd := buildDeleteRemoteCommand("/data/link", info)
	if cmd != "rm -f '/data/link'" {
		t.Fatalf("symlink cmd = %q, want rm -f", cmd)
	}
}

func TestIsRemotePathMissing(t *testing.T) {
	if !isRemotePathMissing(os.ErrNotExist) {
		t.Fatal("expected os.ErrNotExist to be missing")
	}
	if isRemotePathMissing(fmt.Errorf("permission denied")) {
		t.Fatal("expected permission error to not be missing")
	}
	if !isRemotePathMissing(fmt.Errorf("file does not exist")) {
		t.Fatal("expected sftp-style message to be missing")
	}
}
