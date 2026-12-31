package appui

import (
	"github.com/egoist/mygo/ui"
	"testing"
	"time"
)

func TestDesktopShortcuts(t *testing.T) {
	a := newTestApp(t)
	a.Servers.Set([]ServerItem{{ID: 1, Name: "a"}, {ID: 2, Name: "b"}})
	a.recordConnection(2, time.Second)
	a.recentFirst.Set(true)
	if a.filteredServers()[0].ID != 2 {
		t.Fatal("recent")
	}
	a.togglePin(1)

	if a.filteredServers()[0].ID != 1 {
		t.Fatal("pin")
	}
	a.restoreLayoutAtStartup()
	if !a.shortcuts.Peek().Pinned[1] {
		t.Fatal("pin not restored")
	}
	first := newTerminalTab("a", 1, "a", "", "", nil)
	last := newTerminalTab("b", 2, "b", "", "", nil)
	a.TerminalTabs.Set([]*TerminalTab{first, last})
	bar := ui.NewTester(a.tabBar, 1100, 60)
	bar.Frame()
	begin, ok := bar.Find("a")
	end, ok2 := bar.Find("b")
	if !ok || !ok2 {
		t.Fatal(bar.Texts())
	}
	bar.Drag(ui.Point{X: begin.X + 2, Y: begin.Y + 6}, ui.Point{X: end.X + 2, Y: end.Y + 6})
	bar.Frame()
	bar.Close()
	if a.TerminalTabs.Peek()[0] != last {
		t.Fatal("move")
	}
	first.Status.Set("disconnected")
	a.retryLater(first)
	if first.countdown.Peek() != 5 {
		t.Fatal("countdown")
	}
	first.cancelRetry()
	first.Status.Set("connected")
	first.Path.Set("/srv/app")
	tt := ui.NewTester(func() { filePanelView(a, first) }, 410, 510)
	defer tt.Close()
	if tt.HasExactText("收藏") || !tt.HasExactText("上一级") {
		t.Fatal(tt.Texts())
	}
}
