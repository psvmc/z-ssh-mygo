package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/group"
	"z-ssh-mygo/backend/internal/quickcmd"
	"z-ssh-mygo/backend/internal/settings"
	"z-ssh-mygo/backend/internal/terminal"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("ZLINK_DATA_DIR", t.TempDir())
	if err := database.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if err := group.EnsureDefault(); err != nil {
		t.Fatal(err)
	}
	if err := settings.Init(); err != nil {
		t.Fatal(err)
	}
	if err := quickcmd.Init(); err != nil {
		t.Fatal(err)
	}
	return NewApp(terminal.NewManager())
}

func TestMainViewBuilds(t *testing.T) {
	app := newTestApp(t)
	tester := ui.NewTester(app.view, 1280, 720)
	if tester == nil {
		t.Fatal("NewTester returned nil")
	}
	app.ActiveTab.Set("main")
	tester.Frame()
}

func TestDialogsOpen(t *testing.T) {
	app := newTestApp(t)
	tester := ui.NewTester(app.view, 1280, 720)
	if tester == nil {
		t.Fatal("NewTester returned nil")
	}
	cases := []struct {
		name string
		open func()
	}{
		{"server", func() { app.openServerDialog(0) }},
		{"group", func() { app.openGroupDialog(0) }},
		{"prefs", func() { app.PrefsDialog.Set(true) }},
		{"sync", func() { app.SyncDialog.Set(true) }},
		{"about", func() { app.AboutDialog.Set(true) }},
		{"update", func() { app.UpdateDialog.Set(true) }},
		{"import", func() { app.ImportDialog.Set(true) }},
		{"logs", func() { app.openLogsDialog() }},
		{"status", func() { app.openStatusDialog() }},
	}
	for _, c := range cases {
		c.open()
		tester.Frame()
		if err := tester.Click("关闭弹窗"); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
	}
}

func TestServerDialogOpens(t *testing.T) {
	app := newTestApp(t)
	tester := ui.NewTester(app.view, 1280, 720)
	app.openServerDialog(0)
	tester.Frame()
	app.ServerDialog.Set(false)
	tester.Frame()
	app.openGroupDialog(0)
	tester.Frame()
}

func TestDialogModelsPrefill(t *testing.T) {
	app := newTestApp(t)
	app.Settings.Set(SettingsData{AppTheme: "dark", DefaultEditor: "code", DownloadDir: "/tmp/d", GitRepo: "r", GitBranch: "main", GitToken: "t"})
	app.initModels()
	app.prefsModel.fill(app)
	if app.prefsModel.theme.Peek() != 1 || app.prefsModel.editor.Peek() != "code" {
		t.Fatalf("prefs fill wrong: %+v", app.prefsModel)
	}
	app.syncModel.fill(app)
	if app.syncModel.repo.Peek() != "r" || app.syncModel.token.Peek() != "t" {
		t.Fatalf("sync fill wrong")
	}
	app.openServerDialog(0)
	if app.serverModel.port.Peek() != "22" || app.serverModel.serverType.Peek() != "ssh" {
		t.Fatalf("server defaults wrong")
	}
}

func TestToolTitleVerticalAlignment(t *testing.T) {
	for _, tabs := range []bool{false, true} {
		tt := ui.NewTester(func() {
			ui.Dialog(ui.NewSignal(true), func(panel ui.Element) {
				panel.Label("tool-panel")
				if tabs {
					dialogFrameSwitchTool(panel, "网络诊断", ui.NewSignal(0), []string{"测试一", "测试二"}, func() {}, nil)
				} else {
					toolDialogShell(panel, "网络诊断", func() {}, nil)
				}
			})
		}, 900, 560)
		panel, found := tt.Find("tool-panel")
		title, ok := tt.Find("网络诊断")

		if !found || !ok {
			t.Fatal("missing tool panel or title")
		}
		// 1px 面板边框，标题栏高 56px，底边框 1px，左侧内边距 20px。
		if delta := title.X - (panel.X + 21); delta < -1 || delta > 1 {
			t.Errorf("tabs=%v: horizontal offset %v px", tabs, delta)
		}
		if delta := title.Y + title.H/2 - (panel.Y + 1 + 55.0/2); delta < -1 || delta > 1 {
			t.Errorf("tabs=%v: title offset %v px", tabs, delta)
		}
	}
}

func TestFilePanelEnterListedDir(t *testing.T) {
	app := newTestApp(t)
	oldInput, oldResize := doNativeInput, doResizeNative
	defer BindTerminalIO(oldInput, oldResize)
	var sid, sent string
	BindTerminalIO(func(id, chunk string) error { sid = id; sent += chunk; return nil }, nil)
	const dir = "/项目 a/b'c"
	tab := newTerminalTab("test", 1, "测试", "session", dir, nil)
	tab.listedDir = dir
	tab.FileWidth.Set(280)
	tt := ui.NewTester(func() { filePanelView(app, tab) }, 280, 600)
	enter, ok := tt.Find("终端进入")
	if !ok || tt.HasExactText("清空") {
		t.Fatal("unexpected footer buttons")
	}
	right := enter.X + enter.W
	for _, label := range []string{"批量删除", "批量下载"} {
		r, ok := tt.Find(label)
		if !ok || r.Y != enter.Y || r.X < right || r.X+r.W > 280 {
			t.Errorf("%s: %v, enter: %v", label, r, enter)
		}
		right = r.X + r.W
	}
	if err := tt.Click("终端进入"); err != nil {
		t.Fatal(err)
	}
	if sid != "session" || sent != "cd '/项目 a/b'\"'\"'c'\r" || tab.Path.Peek() != dir {
		t.Fatalf("session=%q input=%q", sid, sent)
	}
	sent = ""
	tab.Path.Set("/other")
	if err := tt.Click("终端进入"); err != nil {
		t.Fatal(err)
	}
	tab.listedDir = "/bad\npath"
	tab.Path.Set(tab.listedDir)
	if err := tt.Click("终端进入"); err != nil {
		t.Fatal(err)
	}
	if sent != "" {
		t.Fatalf("unexpected terminal input %q", sent)
	}
}

func TestComposeToolbarAndButtons(t *testing.T) {
	view, _ := newComposePanel(nil, &TerminalTab{})
	tt := ui.NewTester(view, 800, 500)
	label, ok := tt.Find("根路径")
	search, found := tt.Find("搜索")
	if d := label.Y + label.H/2 - search.Y - search.H/2; !ok || !found || d < -1 || d > 1 {
		t.Fatalf("root label %v, search %v", label, search)
	}
	for _, status := range []string{"up", "stopped", "unknown"} {
		var clicked string
		row := ui.NewTester(func() { composeButtons(status, func(label string) { clicked = label }) }, 356, 32)
		var right float32
		for _, name := range composeActions(status) {
			r, ok := row.Find(name)
			if !ok || r.X < right || r.X+r.W > 356 || r.H != 24 {
				t.Errorf("%s: %s %v", status, name, r)
			}
			right = r.X + r.W
			if err := row.Click(name); err != nil || clicked != name {
				t.Fatalf("click %s: %q %v", name, clicked, err)
			}
		}
	}
}

func TestCloseTopDialogOnly(t *testing.T) {
	item := ui.NewSignal("docker")
	ask := ui.NewSignal(false)
	executed := false
	tt := ui.NewTester(func() {
		dialogForWithClose(item, func(name string, panel ui.Element) {
			panel.Label("工具面板")
			dialogFrameSwitchTool(panel, name, ui.NewSignal(0), []string{"Compose 管理", "服务管理"}, func() {
				confirmDialog(ask, "确认操作", "是否执行？", "执行", func() { executed = true })
			}, nil)
		})
	}, 900, 560)
	panel, found := tt.Find("工具面板")
	button, ok := tt.Find("关闭弹窗")
	if !found || !ok || button.X < panel.X+panel.W-50 || button.X+button.W > panel.X+panel.W || button.Y < panel.Y || button.Y+button.H > panel.Y+56 {
		t.Fatalf("panel=%v close=%v", panel, button)
	}
	ask.Set(true)
	tt.Frame()
	if err := tt.Click("关闭弹窗"); err != nil || ask.Peek() || executed || item.Peek() != "docker" {
		t.Fatalf("closing confirmation: %v, ask=%t, executed=%t, item=%q", err, ask.Peek(), executed, item.Peek())
	}
	tt.Frame()
	if err := tt.Click("关闭弹窗"); err != nil || item.Peek() != "" {
		t.Fatalf("closing tool: %v, item=%q", err, item.Peek())
	}
}

func TestSyncProgressDialog(t *testing.T) {
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() { syncProgressDialog(open) }, 900, 560)
	spin, ok := tt.Find("同步进度")
	title, found := tt.Find("正在同步设置")
	closeRect, hasClose := tt.Find("关闭弹窗")
	if !ok || !found || !hasClose || spin.X+spin.W > title.X || title.X+title.W > closeRect.X || !tt.HasText("后台继续") {
		t.Fatalf("spinner=%v title=%v close=%v texts=%v", spin, title, closeRect, tt.Texts())
	}
	if err := tt.Click("关闭弹窗"); err != nil || open.Peek() {
		t.Fatalf("close: %v", err)
	}
}

func TestGroupToggleAlignment(t *testing.T) {
	a := newTestApp(t)
	node := &groupNode{ID: 1, Name: "生产环境", ServerCount: 128, Children: []*groupNode{{ID: 2, Name: "数据库"}}}
	tt := ui.NewTester(func() { ui.Column().Children(func() { groupNodeView(a, node, 0) }) }, 240, 180)
	if !tt.HasExactText("128") || !tt.HasExactText("0") || tt.HasExactText("(128)") {
		t.Fatalf("group counts: %v", tt.Texts())
	}
	for _, action := range []string{"折叠", "展开"} {
		label := action + node.Name
		button, ok := tt.Find(label)
		name, found := tt.Find(node.Name)
		if d := button.Y + button.H/2 - name.Y - name.H/2; !ok || !found || d < -1 || d > 1 {
			t.Fatalf("%s button=%v name=%v", label, button, name)
		}
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if tt.HasExactText("数据库") != (action == "展开") || a.GroupFilter.Peek() != 0 {
			t.Fatalf("%s: %v", label, tt.Texts())
		}
	}
}

func TestGroupRootNotCollapsible(t *testing.T) {
	a := newTestApp(t)
	root := &groupNode{ID: 0, Name: "全部服务器", ServerCount: 2, Children: []*groupNode{
		{ID: 1, Name: "生产环境", ServerCount: 2, Children: []*groupNode{{ID: 2, Name: "数据库", ServerCount: 1}}},
	}}
	tt := ui.NewTester(func() { ui.Column().Children(func() { groupNodeView(a, root, 0) }) }, 240, 180)
	// 根节点「全部服务器」不显示展开/折叠图标
	for _, label := range []string{"折叠全部服务器", "展开全部服务器"} {
		if _, ok := tt.Find(label); ok {
			t.Fatalf("root node should not have toggle %q: %v", label, tt.Texts())
		}
	}
	if !tt.HasExactText("生产环境") || !tt.HasExactText("数据库") {
		t.Fatalf("root node should stay expanded: %v", tt.Texts())
	}
	// 子分组仍可折叠/展开
	if err := tt.Click("折叠生产环境"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if tt.HasExactText("数据库") {
		t.Fatalf("sub group should collapse: %v", tt.Texts())
	}
	if err := tt.Click("展开生产环境"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if !tt.HasExactText("数据库") {
		t.Fatalf("sub group should expand: %v", tt.Texts())
	}
}

func TestOptionalToolActions(t *testing.T) {
	var heights [2]float32
	for i, actions := range []func(){nil, func() { dlgDefaultButton("刷新", func() {}) }} {
		open := ui.NewSignal(true)
		tt := ui.NewTester(func() {
			dialogWithClose(open, func(panel ui.Element) {
				toolDialogShell(panel, "工具", func() { ui.Box().Label("内容区").Style(fullSize) }, actions)
			})
		}, 900, 560)
		body, ok := tt.Find("内容区")
		if !ok || tt.HasExactText("关闭") || tt.HasExactText("刷新") != (actions != nil) {
			t.Fatal(tt.Texts())
		}
		heights[i] = body.H
		if err := tt.Click("关闭弹窗"); err != nil || open.Peek() {
			t.Fatal("close", err)
		}
	}
	if heights[0] <= heights[1] {
		t.Fatalf("body heights without and with actions: %v", heights)
	}
}

func TestEditServerPasswordVisibility(t *testing.T) {
	a := newTestApp(t)
	m := newServerFormModel()
	const sample = "test-only-密码"
	if err := m.fill(a, 1, &ServerDetail{Password: sample}); err != nil {
		t.Fatal(err)
	}
	a.ServerDialog.Set(true)
	tt := ui.NewTester(func() { serverForm(a, m) }, 1000, 720)
	defer tt.Close()
	check := func(hidden bool) {
		t.Helper()
		label := "查看密码"
		if !hidden {
			label = "隐藏密码"
		}
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("missing %s", label)
		}
		tt.ClickAt(ui.Point{X: r.X - 40, Y: r.Y + r.H/2})
		tt.Frame()
		state := tt.TextInputState()
		if state.Traits.Secure != hidden || hidden && state.Text != "" || !hidden && state.Text != sample || m.password.Peek() != sample {
			t.Fatal("wrong password field state")
		}
	}
	toggle := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	check(true)
	toggle("查看密码")
	check(false)
	toggle("隐藏密码")
	check(true)
	toggle("查看密码")
	toggle("取消")
	a.ServerDialog.Set(true)
	tt.Frame()
	check(true)
}
