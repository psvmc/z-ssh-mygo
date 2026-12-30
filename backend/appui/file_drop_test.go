package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestRemoteDragOverlay(t *testing.T) {
	app := newTestApp(t)
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			prev := ansiDark
			defer func() { ansiDark = prev }()
			tab := newTerminalTab("test", 1, "demo", "mock", "/data", nil)
			dir := "/data/projects/production/releases/docker-compose"
			tab.listedDir = dir
			tab.Path.Set(dir)
			tab.Files.Set([]FileItem{{Name: "project", Path: dir + "/project", IsDir: true}, {Name: "deploy.sh", Path: dir + "/deploy.sh"}})
			tab.FileWidth.Set(320)
			tt := ui.NewTester(func() { applyTheme(ui.Current(), theme); filePanelView(app, tab) }, 480, 480)
			defer tt.Close()
			pt := ui.Point{X: 136, Y: 196}
			if tt.HasExactText("松开即可上传") || !tt.DragFiles(pt) {
				t.Fatal("drag enter")
			}
			tt.Frame()
			if !tt.HasExactText("松开即可上传") || !tt.HasExactText(dir) {
				t.Fatal(tt.Texts())
			}
			if r, ok := tt.Find("拖放上传区域"); !ok || r.W < 300 || r.H < 455 || r.X+r.W > 320 {
				t.Fatal(r)
			}
			if !tt.DragFiles(ui.Point{X: 150, Y: 250}) {
				t.Fatal("overlay blocked file drag")
			}
			if tt.DragFiles(ui.Point{X: 400, Y: 200}) {
				t.Fatal("outside panel")
			}
			tt.Frame()
			if tt.HasExactText("松开即可上传") {
				t.Fatal("stale overlay")
			}
			tt.DragFiles(pt)
			tt.Frame()
			tt.DragFilesOut()
			tt.Frame()
			if tt.HasExactText("松开即可上传") {
				t.Fatal("cancelled drag")
			}
			tab.Path.Set("/not-loaded")
			tt.DragFiles(pt)
			tt.Frame()
			if !tt.HasExactText("暂时无法上传") {
				t.Fatal(tt.Texts())
			}
			if !tt.DropFiles(pt, "example.txt") {
				t.Fatal("drop event not handled")
			}
			tt.Frame()
			if tt.HasExactText("暂时无法上传") || len(tab.Tasks.Peek()) != 0 {
				t.Fatal("invalid drop")
			}
		})
	}
}
