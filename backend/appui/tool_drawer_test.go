package appui

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestDrawerLayout(t *testing.T) {
	for _, tc := range []struct {
		theme string
		w     int
	}{{"light", 960}, {"dark", 500}} {
		t.Run(tc.theme, func(t *testing.T) {
			prev := ansiDark
			defer func() { ansiDark = prev }()
			a := newTestApp(t)
			tab := newTerminalTab("a", 1, "杭州生产服务器", "", "/", nil)
			tab.ToolOpen.Set(true)
			view := ui.NewTester(func() {
				a.post = ui.Current().Post
				applyTheme(ui.Current(), tc.theme)
				toolDrawer(a, tab)
			}, float32(tc.w), 760)
			view.Frame()
			view.Frame()
			click := func(s string) {
				t.Helper()
				if err := view.Click(s); err != nil {
					t.Fatal(err, view.Texts())
				}
				view.Frame()
			}
			click("网络")
			if !view.HasExactText("端口查询") || view.HasExactText("定时任务") {
				t.Fatal(view.Texts())
			}
			click("全部")
			click("收藏Docker管理")
			if len(a.favoriteTools.Peek()) != 1 || !tab.ToolOpen.Peek() {
				t.Fatal("favorite action failed")
			}
			click("收藏")
			if !view.HasExactText("Docker管理") || view.HasExactText("定时任务") {
				t.Fatal(view.Texts())
			}
			a.favoriteTools.Set(nil)
			a.restoreLayoutAtStartup()
			view.Frame()
			if !view.HasExactText("Docker管理") {
				t.Fatal("favorite not restored")
			}
			click("取消收藏Docker管理")
			if !view.HasExactText("还没有收藏工具") {
				t.Fatal(view.Texts())
			}
			click("查看全部工具")
			view.Type("不存在的工具")
			view.Frame()
			if !view.HasExactText("没有匹配的工具") {
				t.Fatal(view.Texts())
			}
			click("查看全部工具")
			view.Type("compose")
			view.Frame()
			if !view.HasExactText("Docker管理") || view.HasExactText("定时任务") {
				t.Fatal(view.Texts())
			}
			view.Key(0, ui.KeyEnter)
			view.Frame()
			if tab.ToolOpen.Peek() || tab.dialogOpen.Peek() != "docker" {
				t.Fatal("search activation failed")
			}
		})
	}
}
func TestDrawerCatalog(t *testing.T) {
	for _, v := range toolSpecs {
		d := toolDetails[v.ID]
		if d.symbol == nil || d.summary == "" || len(toolMatches(v.Group, v.ID, nil)) == 0 {
			t.Fatal(v.ID)
		}
	}
	if len(toolMatches("全部", "docker compose", nil)) != 1 || len(toolMatches("网络", "docker", nil)) != 0 {
		t.Fatal("filter")
	}
}
