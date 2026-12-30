package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"

	"testing"
)

func TestDropdownMenus(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			prev := ansiDark
			defer func() { ansiDark = prev }()
			selected := ui.NewSignal("1")
			clicked := false
			tt := ui.NewTester(func() {
				applyTheme(ui.Current(), theme)
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Start), s.Padding(24), s.Gap(16), s.Background(colBG))).Children(func() {
					dlgSelect(selected, []string{"1", "2", "3", "4"}, []string{"生产环境", "开发", "本地测试服务器", "备用"}, 240)
					actionMenu("更多", btnToolbar, func(m *ui.Menu) {
						m.Item("创建副本").OnClick(func() { clicked = true })
						m.Separator()
						m.Item("删除").Danger().OnClick(func() {})
					})
				})
			}, 500, 290)
			defer tt.Close()
			click := func(label string) {
				t.Helper()
				if err := tt.Click(label); err != nil {
					t.Fatalf("%s %v %v", label, err, tt.Texts())
				}
				tt.Frame()
			}
			click("生产环境")

			short, ok := tt.Find("开发")
			long, found := tt.Find("本地测试服务器")
			if !ok || !found || short.X != long.X {
				t.Errorf("unaligned menu %v %v", short, long)
			}
			click("开发")
			if selected.Peek() != "2" {
				t.Error("selection not applied")
			}
			click("更多")

			click("创建副本")
			if !clicked {
				t.Error("action not applied")
			}
		})
	}
}

func TestServerMoreMenuIcons(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			prev := ansiDark
			defer func() { ansiDark = prev }()
			a := newTestApp(t)
			a.initModels()
			a.Servers.Set([]ServerItem{{ID: 1, Name: "生产服务器", Host: "192.168.0.1", Port: 22, Type: "ssh", GroupID: 1, GroupName: "默认分组"}})
			a.Groups.Set([]GroupItem{{ID: 1, Name: "默认分组"}})
			tt := ui.NewTester(func() {
				a.post = ui.Current().Post
				applyTheme(ui.Current(), theme)
				ui.Column().Style(rootCol).Children(func() { serverManageView(a) })
			}, 1280, 720)
			defer tt.Close()
			tt.Frame()
			if err := tt.Click("更多"); err != nil {
				t.Fatalf("open more menu: %v %v", err, tt.Texts())
			}
			tt.Frame()
			for _, label := range []string{"导入/导出", "连接日志", "状态监控", "同步设置", "偏好设置", "应用简介"} {
				if !tt.HasExactText(label) {
					t.Fatalf("missing menu item %q: %v", label, tt.Texts())
				}
			}
			// 每个菜单项都配置了小图标（模板图标）。
			for _, svg := range []*ui.SVG{iconDocumentSVG, iconListSVG, iconMonitorSVG, iconSettingSVG, iconToolsSVG, iconInfoSVG} {
				if moreMenuIcons[svg] == nil {
					t.Fatalf("menu icon missing for %s", svgName(svg))
				}
			}
			// 点击带图标的菜单项仍能正常打开对应窗口。
			if err := tt.Click("应用简介"); err != nil {
				t.Fatalf("click menu item: %v %v", err, tt.Texts())
			}
			tt.Frame()
			if !a.AboutDialog.Peek() {
				t.Fatal("about dialog not opened")
			}
		})
	}
}

func TestSelectScrollAndContextMenu(t *testing.T) {
	options := make([]string, 40)
	for i := range options {
		options[i] = "选项" + strconv.Itoa(i)
	}
	value := ui.NewSignal(options[0])
	open := ui.NewSignal(true)
	invoked := false
	tt := ui.NewTester(func() {
		modalDialog(open, "分组", 420, func() {
			dlgSelect(value, options, nil, 0)
			ui.Text("打开菜单").PopoverMenu(func(m *ui.Menu) {
				styleMenu(m)
				m.Item("编辑").OnClick(func() { invoked = true })
			})
		}, nil)
	}, 900, 560)
	defer tt.Close()
	if err := tt.Click(options[0]); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyEnd)
	tt.Frame()
	if last, ok := tt.Find(options[39]); !ok || last.Y < 0 || last.Y+last.H > 560 {
		t.Errorf("last option not visible %v", last)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if value.Peek() != options[39] || !open.Peek() {
		t.Fatalf("selection=%s dialog=%v", value.Peek(), open.Peek())
	}
	if err := tt.RightClick("打开菜单"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("编辑"); err != nil || !invoked {
		t.Fatal("context menu", err)
	}
}

func TestServerGroupSelectWidth(t *testing.T) {
	a := newTestApp(t)
	a.serverModel = newServerFormModel()
	a.openServerDialog(0)
	for _, w := range []float32{900, 1280} {
		tt := ui.NewTester(func() { serverForm(a, a.serverModel) }, w, 720)
		selectBox, ok := tt.Find("选择所属分组")
		port, found := tt.Find("22")
		if !ok || !found || selectBox.X != port.X || selectBox.W != port.W || selectBox.H != serverInputHeight || port.H != serverInputHeight {
			t.Errorf("width %v: select %v, port %v", w, selectBox, port)
		}
		tt.Close()
	}
}
