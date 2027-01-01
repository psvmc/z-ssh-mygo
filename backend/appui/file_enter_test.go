package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestDirEnterOverlayBlocksListClicks(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("t1", 1, "srv", "sid", "/root", nil)
	tab.Files.Set([]FileItem{
		{Name: "sub", Path: "/root/sub", IsDir: true},
		{Name: "readme.txt", Path: "/root/readme.txt", Size: 12},
	})
	tab.listedDir = "/root"
	tab.dirEntering.Set(true)

	tt := ui.NewTester(func() {
		ui.Column().Style(fullSize).Children(func() { filePanelView(a, tab) })
	}, 420, 520)
	defer tt.Close()
	tt.Frame()

	if !tt.HasExactText("正在进入目录…") {
		t.Fatalf("enter overlay not shown: %v", tt.Texts())
	}
	overlay, ok := tt.Find("正在进入目录遮罩")
	if !ok {
		t.Fatal("overlay bounds not found")
	}
	parentRow, ok2 := tt.Find("上一级")
	footer, ok3 := tt.Find("批量下载")
	if !ok2 || !ok3 {
		t.Fatalf("layout labels missing: parent=%v footer=%v", ok2, ok3)
	}
	if overlay.Y < parentRow.Y+parentRow.H || overlay.Y+overlay.H > footer.Y+1 {
		t.Fatalf("overlay should cover only the file list area: overlay=%+v parent=%+v footer=%+v", overlay, parentRow, footer)
	}
	if err := tt.Click("readme.txt"); err == nil {
		t.Fatal("file list should be blocked while entering a directory")
	}
	if err := tt.Click("sub"); err == nil {
		t.Fatal("folder list should be blocked while entering a directory")
	}
	if tab.fileHighlight.Peek() != "" {
		t.Fatalf("blocked click selected a file: %q", tab.fileHighlight.Peek())
	}

	tab.dirEntering.Set(false)
	tt.Frame()
	if tt.HasExactText("正在进入目录…") {
		t.Fatal("enter overlay should hide after transition")
	}
	if err := tt.Click("readme.txt"); err != nil {
		t.Fatal("file list should be clickable after transition:", err)
	}
	if tab.fileHighlight.Peek() != "/root/readme.txt|readme.txt" {
		t.Fatalf("click not handled after transition: %q", tab.fileHighlight.Peek())
	}
}

func TestEnterDirShowsOverlayUntilAnimationEnds(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("t2", 1, "srv", "sid", "/root", nil)
	tab.Files.Set([]FileItem{{Name: "sub", Path: "/root/sub", IsDir: true}})
	tab.listedDir = "/root"

	tt := ui.NewTester(func() {
		a.post = ui.Current().Post
		ui.Column().Style(fullSize).Children(func() { filePanelView(a, tab) })
	}, 420, 520)
	defer tt.Close()
	tt.Frame()

	tab.enterDir(a, "/root/sub")
	if tab.Path.Peek() != "/root/sub" || !tab.dirEntering.Peek() {
		t.Fatalf("enterDir state path=%q entering=%v", tab.Path.Peek(), tab.dirEntering.Peek())
	}
	tt.Frame()
	if !tt.HasExactText("正在进入目录…") {
		t.Fatalf("enter overlay not shown: %v", tt.Texts())
	}

	deadline := time.Now().Add(2 * time.Second)
	for tab.dirEntering.Peek() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		tt.Frame()
	}
	if tab.dirEntering.Peek() {
		t.Fatal("enter overlay did not hide after loading and animation")
	}
}
