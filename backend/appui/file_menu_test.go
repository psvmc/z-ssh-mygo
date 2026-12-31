package appui

import (
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestRemoteFileContextMenu(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("t", 1, "demo", "", "/srv", nil)
	for _, dir := range []bool{false, true} {
		f := FileItem{Name: "data", Path: "/srv/data", IsDir: dir}
		tt := ui.NewTester(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.End), s.Justify(s.End), s.Background(colBG))).Children(func() {
				ui.Text("data").PopoverMenu(tab.fileMenu(a, f))
			})
		}, 540, 340)
		defer tt.Close()
		if err := tt.RightClick("data"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		for _, label := range []string{"创建软链接", "创建软连接", "压缩为 ZIP"} {
			if tt.HasExactText(label) {
				t.Fatal(label)
			}
		}
		for _, label := range []string{"下载", "重命名", "删除"} {
			if r, ok := tt.Find(label); !ok || r.Y < 0 || r.Y+r.H > 340 {
				t.Fatal(label, r, tt.Texts())
			}
		}
		if !dir {
			if err := tt.Hover("压缩与解压"); err != nil {
				t.Fatal(err)
			}
			tt.Advance(time.Second)
			tt.Frame()

			for _, label := range []string{"压缩为 ZIP", "压缩为 tar.gz", "解压"} {
				if r, ok := tt.Find(label); !ok || r.X < 0 || r.X+r.W > 540 || r.Y+r.H > 340 {
					t.Fatal(label, r, tt.Texts())
				}
			}
		} else {
			if err := tt.Click("删除"); err != nil || tab.dialogOpen.Peek() != "file-delete" || tab.Selected.Peek() != f.Key() {
				t.Fatal(err, tab.dialogOpen.Peek())
			}
		}
	}
}
func TestSymlinkSelectionPreview(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("t", 1, "demo", "test", "/srv", nil)
	for _, width := range []float32{1080, 760} {
		b := newRemoteBrowser(a, ui.NewSignal("test"), "选择指向目标", false, false)
		b.input.Set("/srv/releases")
		target := "/srv/releases/production/deployments/2026-12-10/release-app-server"
		b.files.Set([]FileItem{{Name: "release", Path: "/srv/releases/release", Resolve: target, IsDir: true}})
		tt := ui.NewTester(func() {
			ui.Column().Style(rootCol).Children(func() {
				ui.Dialog(ui.NewSignal(true), func(panel ui.Element) { symlinkForm(a, tab, panel, b, "/srv") })
			})
		}, width, width/2+100)
		defer tt.Close()
		tt.Frame()
		settings, hasSettings := tt.Find("软连接设置")
		browser, hasBrowser := tt.Find("选择指向目标")
		if !hasSettings || !hasBrowser || settings.X+settings.W >= browser.X {
			t.Fatalf("unexpected symlink layout at width %v: %v %v", width, settings, browser)
		}
		if err := tt.Click("选择"); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		if r, ok := tt.Find(target); !ok || r.Y+r.H > width/2+20 {
			t.Fatalf("target outside preview at width %v: %v", width, r)
		}
		if tt.HasExactText("已选") || tt.HasExactText("选择") || !tt.HasExactText(target) {
			t.Fatal(tt.Texts())
		}
		if err := tt.Click("输入软连接名称"); err != nil {
			t.Fatal(err)
		}
		tt.Type("/")
		tt.Frame()
		if !tt.HasExactText("请输入有效名称，不能使用 /、. 或 ..") {
			t.Fatal(tt.Texts())
		}
	}
}

func TestCompactFileDialogs(t *testing.T) {
	for _, action := range []string{"chmod", "delete"} {
		t.Run(action, func(t *testing.T) {
			a := newTestApp(t)
			tab := newTerminalTab("t", 1, "demo", "", "/srv", nil)
			f := FileItem{Name: "config", Path: "/srv/releases/production/configuration/long-directory-name/application/config"}
			tab.Files.Set([]FileItem{f})
			tab.Selected.Set(f.Key())
			tab.openFileDialog(a, action)
			tt := ui.NewTester(func() {
				ui.Column().Style(rootCol).Children(func() {
					ui.Dialog(ui.NewSignal(true), func(panel ui.Element) {
						panel.Label("文件面板")
						tab.renderFileDialog(a, tab.dialogOpen.Peek(), panel)
					})
				})
			}, 1280, 720)
			defer tt.Close()
			tt.Frame()
			r, ok := tt.Find("文件面板")
			if !ok || r.W > 381 || r.H > 300 || r.H < 120 {
				t.Fatal(r, tt.Texts())
			}
			labels := []string{f.Path, "取消", "确定", "权限 (如 755)"}
			if action == "delete" {
				labels = []string{f.Path, f.Name, "取消", "删除", "确认删除", "删除后无法恢复。"}
				if r.H > 260 {
					t.Fatal(r)
				}
			}
			for _, label := range labels {
				if box, found := tt.Find(label); !found || box.Y < r.Y || box.Y+box.H > r.Y+r.H || box.X+box.W > r.X+r.W {
					t.Fatal(label, box, r)
				}
			}
			if err := tt.Click("取消"); err != nil || tab.dialogOpen.Peek() != "" {
				t.Fatal(err)
			}
		})
	}
}

func TestFilePanelContextSelection(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("t", 1, "demo", "", "/srv", nil)
	tab.FileWidth.Set(380)
	files := []FileItem{{Name: "docs", Path: "/srv/docs", IsDir: true}, {Name: "readme.txt", Path: "/srv/readme.txt"}}
	tab.Files.Set(files)
	tt := ui.NewTester(func() { filePanelView(a, tab) }, 380, 600)
	defer tt.Close()
	tt.Frame()
	if tab.Selected.Peek() != "" {
		t.Fatal("initial render selected a row")
	}
	for _, f := range files {
		if err := tt.RightClick(f.Name); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
		if !tt.HasExactText("复制路径") || tab.fileHighlight.Peek() != f.Key() {
			t.Fatalf("menu highlight %q, want %q", tab.fileHighlight.Peek(), f.Key())
		}
		tt.Key(0, ui.KeyEscape)
		tt.Frame()
		if tt.HasExactText("复制路径") || tab.fileHighlight.Peek() != "" {
			t.Fatal("highlight remained after dismissing menu", tt.Texts())
		}
	}
	if err := tt.RightClick(files[1].Name); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("重命名"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tab.fileHighlight.Peek() != "" || tab.Selected.Peek() != files[1].Key() || tab.dialogOpen.Peek() != "file-rename" {
		t.Fatal("rename must keep its target without highlighting the row")
	}
}
