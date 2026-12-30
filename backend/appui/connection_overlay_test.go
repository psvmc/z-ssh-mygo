package appui

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestTabConnectionOverlay(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			prev := ansiDark
			defer func() { ansiDark = prev }()
			a := newTestApp(t)
			tab := newTerminalTab("web", 1, "杭州服务器 · web-01", "", "", nil)
			tab.Status.Set("connecting")
			a.ActiveTab.Set(tab.ID)
			a.TerminalTabs.Set([]*TerminalTab{tab})
			tt := ui.NewTester(func() {
				a.post = ui.Current().Post
				applyTheme(ui.Current(), theme)
				ui.Column().Style(rootCol).Children(func() {
					a.tabBar()
					ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(12)).Hidden(func() bool { return a.ActiveTab.Get() != tab.ID }).Children(func() { a.terminalView(tab) })
				})
			}, 940, 560)
			defer tt.Close()
			tt.Frame()
			mask, ok := tt.Find("连接遮罩")
			home, found := tt.Find("服务器列表")
			if !ok || !found || mask.Y < home.Y+home.H || mask.X < 10 || mask.W < 900 || mask.H < 450 || !tt.HasExactText("正在连接服务器…") {
				t.Fatal(mask, home, tt.Texts())
			}
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatal(label, err, tt.Texts())
				}
				tt.Frame()
			}
			tools, ok := tt.Find("常用工具")
			if !ok {
				t.Fatal(tt.Texts())
			}
			tt.ClickAt(ui.Point{X: tools.X + 5, Y: tools.Y + 5})
			tt.Frame()
			if tab.ToolOpen.Peek() {
				t.Fatal("toolbar received a click through the mask")
			}
			click("服务器列表")
			if a.ActiveTab.Peek() != "main" {
				t.Fatal("tab switch blocked")
			}
			click(tab.ServerName)
			if a.ActiveTab.Peek() != tab.ID || !tt.HasExactText("正在连接服务器…") {
				t.Fatal(tt.Texts())
			}
			tab.Status.Set("error")
			tt.Frame()
			if _, ok := tt.Find("连接遮罩"); ok || !tt.HasExactText("连接失败") {
				t.Fatal(tt.Texts())
			}
			tab.Status.Set("reconnecting")
			tt.Frame()
			if !tt.HasExactText("正在重新连接服务器…") {
				t.Fatal(tt.Texts())
			}
			tab.Status.Set("connected")
			tt.Frame()
			if _, ok := tt.Find("连接遮罩"); ok {
				t.Fatal("overlay stayed after connection")
			}
			click("隐藏文件")
			if tab.ShowFiles.Peek() {
				t.Fatal("connected workspace still disabled")
			}
		})
	}
}
