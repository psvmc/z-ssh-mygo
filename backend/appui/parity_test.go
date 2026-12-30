package appui

import (
	"github.com/egoist/mygo/ui"
	"github.com/xuri/excelize/v2"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"z-ssh-mygo/backend/internal/server"
)

func TestServerListInteractions(t *testing.T) {
	a := newTestApp(t)
	a.initModels()
	a.Servers.Set([]ServerItem{{ID: 1, Name: "生产服务器", Host: "192.168.0.1", Port: 22, Type: "ssh", GroupID: 1, GroupName: "默认分组", Username: "root"}})
	a.Groups.Set([]GroupItem{{ID: 1, Name: "默认分组"}})
	show := ui.NewTester(func() {
		a.post = ui.Current().Post
		ui.Column().Style(rootCol).Children(func() { a.titleBar(); a.tabBar(); serverManageView(a) })
		a.registerDialogs()
	}, 1280, 720)
	show.Frame()
	if !show.HasExactText("生产服务器") {
		t.Fatal(show.Texts())
	}
	if err := show.Click("默认分组"); err != nil {
		t.Fatal(err)
	}
	show.Frame()
	if a.GroupFilter.Peek() != 1 {
		t.Fatal("group was not selected")
	}
	if err := show.Click("+ 添加服务器"); err != nil {
		t.Fatal(err)
	}
	show.Frame()
	if a.serverModel.groupID.Peek() != "1" || !a.ServerDialog.Peek() {
		t.Fatal("new server not in selected group")
	}
}
func TestToolBuild(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("abc", 1, "开发服务器", "", "/", nil)
	tab.Files.Set([]FileItem{{Name: "home", Path: "/home", IsDir: true}, {Name: "config", Path: "/config", Size: 30}})
	show := ui.NewTester(func() {
		a.post = ui.Current().Post
		ui.Column().Style(rootCol).Children(func() { a.titleBar(); a.tabBar(); a.terminalView(tab) })
		a.initModels()
		a.registerDialogs()
	}, 1280, 720)
	show.Frame()
	if !show.HasExactText("远程文件") {
		t.Fatal(show.Texts())
	}
	tab.ToolOpen.Set(true)
	show.Frame()
	if !show.HasExactText("Docker管理") {
		t.Fatal(show.Texts())
	}
	tab.ToolOpen.Set(false)
	show.Frame()
	for _, spec := range toolSpecs {
		t.Log(spec.ID)
		tab.dialogOpen.Set(spec.ID)
		show.Frame()
		show.Frame()
		if spec.ID == "docker" {
			if !show.HasExactText("Compose 管理") {
				t.Fatal(show.Texts())
			}
		}
		tab.dialogOpen.Set("")
		show.Frame()
	}
	for _, id := range []string{"file-batch-delete", "file-batch-download", "file-rename", "file-delete", "file-chmod", "file-symlink", "file-create"} {
		tab.dialogOpen.Set(id)
		show.Frame()
		if id == "file-batch-delete" {
			if !show.HasExactText("全选（2 项）") {
				t.Fatal(show.Texts())
			}
		}
		if id == "file-batch-download" {
			if !show.HasExactText("确认下载") {
				t.Fatal(show.Texts())
			}
		}
		tab.dialogOpen.Set("")
		show.Frame()
	}
	for _, id := range []string{"file-migrate", "cross-server-migrate", "batch-replace"} {
		tab.dialogOpen.Set(id)
		show.Frame()
		show.Frame()
		want := map[string]string{"file-migrate": "迁移方式", "cross-server-migrate": "PUSH（当前 → 其他）", "batch-replace": "替换规则"}[id]
		if !show.HasExactText(want) {
			t.Fatal(id, show.Texts())
		}
		tab.dialogOpen.Set("")
		show.Frame()
	}

}

func TestTabSelectionAndCleanup(t *testing.T) {
	a := newTestApp(t)
	called := 0
	var tabs []*TerminalTab
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		tabs = append(tabs, newTerminalTab(id, 1, strings.Repeat("服务器", 6), "", "", func() { called++ }))
	}
	a.TerminalTabs.Set(tabs)
	a.ActiveTab.Set("b")
	hidden := overflowTabs(tabs, "b", 600)
	if len(hidden) == 0 || hidden["b"] {
		t.Fatal(hidden)
	}
	a.closeTabs(tabs[1:3])
	if a.ActiveTab.Peek() != "d" || called != 2 || len(a.TerminalTabs.Peek()) != 3 {
		t.Fatal("close selection mismatch")
	}
	a.closeTabs(a.TerminalTabs.Peek())
	if a.ActiveTab.Peek() != "main" || called != 5 {
		t.Fatal("session cleanup mismatch")
	}
}
func TestFilterAndExcelExport(t *testing.T) {
	a := newTestApp(t)
	a.Groups.Set([]GroupItem{{ID: 5, Name: "主分组"}, {ID: 6, Name: "开发", ParentID: 5}})
	a.Servers.Set([]ServerItem{{ID: 2, GroupID: 6, Name: "B", GroupName: "开发", Port: 2222, Type: "ssh"}, {ID: 1, GroupID: 5, Name: "A", Type: "rdp"}, {ID: 3, Name: "C", Type: "ssh"}})
	a.GroupFilter.Set(5)
	if total, ssh, rdp := a.serverTypeCounts(); total != 2 || ssh != 1 || rdp != 1 {
		t.Fatal(total, ssh, rdp)
	}
	for _, kw := range []string{"开发", "2222", "b"} {
		a.Keyword.Set(kw)
		if rows := a.filteredServers(); len(rows) != 1 || rows[0].ID != 2 {
			t.Fatal(kw, rows)
		}
	}
	id1, err := server.Create("A", "localhost", 22, "root", "=1+1", "", "password", "ssh", 0)
	if err != nil {
		t.Fatal(err)
	}
	id2, err := server.Create("B", "localhost", 3389, "guest", "sample", "", "password", "rdp", 0)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "servers.xlsx")
	if err := a.writeServers(path, []ServerItem{{ID: id2}, {ID: id1}}); err != nil {
		t.Fatal(err)
	}
	f, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	for cell, want := range map[string]string{"B2": "B", "C2": "Windows", "B3": "A", "H3": "=1+1", "I1": "私钥"} {
		if got, err := f.GetCellValue("服务器列表", cell); got != want || err != nil {
			t.Fatal(cell, got, err)
		}
	}
	if formula, _ := f.GetCellFormula("服务器列表", "H3"); formula != "" {
		t.Fatal("credential interpreted as formula")
	}
}
func TestLoginPromptRows(t *testing.T) {
	const prompt = "[root@host ~]# "
	stream := []byte("Last login: today\r\n\r\nWelcome\r\n\r\n" + prompt + "\r\n\x1b]0;root@host:~\x07\x1b[?2004h" + prompt)
	for split := 0; split <= len(stream); split++ {
		screen := newTermScreen(80, 24)
		screen.Feed(stream[:split])
		screen.Feed(stream[split:])
		if screen.curLine != 5 || screen.curCol != len(prompt) {
			t.Fatalf("split %d: cursor at (%d,%d)", split, screen.curLine, screen.curCol)
		}
		for _, row := range []int{4, 5} {
			for col, ch := range prompt {
				if screen.lines[row][col].r != ch {
					t.Fatalf("split %d: prompt mismatch at (%d,%d)", split, row, col)
				}
			}
		}
	}
}

func TestTerminalTextAndResize(t *testing.T) {
	screen := newTermScreen(80, 24)
	data := []byte("中文A")
	for _, b := range data {
		screen.Feed([]byte{b})
	}
	if screen.lines[0][0].r != '中' || screen.lines[0][2].r != '文' || screen.curCol != 5 {
		t.Fatal(screen.curCol)
	}
	screen.Feed([]byte(strings.Repeat("\r\nline", 40)))
	screen.resize(40, 10)
	screen.scrollBy(5)
	if screen.scroll != 5 || screen.lines[screen.curLine][0].r != 'l' {
		t.Fatal("resize lost terminal content")
	}
}
func TestTerminalInput(t *testing.T) {
	a := newTestApp(t)
	var sent strings.Builder
	oldInput, oldResize := doNativeInput, doResizeNative
	defer BindTerminalIO(oldInput, oldResize)
	BindTerminalIO(func(_, chunk string) error { sent.WriteString(chunk); return nil }, func(string, int, int) error { return nil })
	tab := newTerminalTab("a", 1, "测试", "fake", "/", nil)
	a.ActiveTab.Set("a")
	show := ui.NewTester(func() {
		a.post = ui.Current().Post
		ui.Column().Style(rootCol).Children(func() { terminalScreenView(a, tab) })
	}, 800, 500)
	show.Frame()
	show.ClickAt(ui.Point{X: 100, Y: 150})
	show.Frame()
	show.Type("你好")
	show.Frame()
	show.Key(0, ui.KeyUp)
	show.Key(0, ui.KeyEnter)
	show.Frame()
	tab.feed([]byte("root@host:~# " + strings.Repeat("iW0.", 12) + "中文abc"))
	show.Frame()
	// 13 个提示符字符、48 个 ASCII 字符、两个汉字和三个尾字符。
	if tab.Screen.curCol != 68 {
		t.Fatalf("wrong column %d", tab.Screen.curCol)
	}
	img := show.Image()
	x := int(2*terminalInset + float32(tab.Screen.curCol)*terminalCellWidth + 0.5)
	found := false
	for i := x - 1; i <= x+1; i++ {
		c := img.RGBAAt(i, 22)
		if c.G > 120 && c.R < 70 && c.B < 125 {
			found = true
		}
	}
	if !found {
		t.Fatal("cursor not painted at the expected mixed-width column")
	}
	tab.feed([]byte("\x1b[3De\u0301"))
	if tab.Screen.curCol != 66 {
		t.Fatal("combining mark moved the cursor")
	}
	if sent.String() != "你好\x1b[A\r" {
		t.Fatalf("sent %q", sent.String())
	}
}
func TestQuickCommandList(t *testing.T) {
	a := newTestApp(t)
	var g struct{ Data quickGroupItem }
	if err := a.Client.Post(commandGroups, map[string]string{"name": "开发测试"}, &g); err != nil {
		t.Fatal(err)
	}
	if err := a.Client.Post(commandPath, quickCommandItem{GroupID: g.Data.ID, Name: "示例命令", Command: "pwd"}, nil); err != nil {
		t.Fatal(err)
	}
	show := ui.NewTester(func() { a.post = ui.Current().Post; quickCommandDialog(a) }, 1280, 720)
	a.QuickCmdDialog.Set(true)
	until := time.Now().Add(2 * time.Second)
	for !show.HasExactText("开发测试") && time.Now().Before(until) {
		show.Frame()
		time.Sleep(time.Millisecond)
	}
	if err := show.Click("开发测试"); err != nil {
		t.Fatal(err, show.Texts())
	}
	show.Frame()
	if !show.HasExactText("示例命令") {
		t.Fatal(show.Texts())
	}
	if err := show.Click("＋ 添加指令"); err != nil {
		t.Fatal(err)
	}
	show.Frame()
	if !show.HasExactText("保存") {
		t.Fatal(show.Texts())
	}
	if !show.HasExactText("添加指令") {
		t.Fatal(show.Texts())
	}
}

func TestAlternateScreenRestore(t *testing.T) {
	s := newTermScreen(20, 5)
	s.Feed([]byte(strings.Repeat("a", 20) + "\r\nshell$ "))
	if s.curLine != 1 {
		t.Fatal("unexpected blank line")
	}
	s.Feed([]byte("\x1b[?1049h\x1b[?25l" + strings.Repeat("top\r\n", 30)))
	if len(s.lines) != 5 || s.showCur {
		t.Fatal("alternate screen leaked history")
	}
	s.resize(30, 6)
	s.Feed([]byte("\x1b[?1049l"))
	if !s.showCur || s.curLine != 1 || s.lines[1][5].r != '$' || s.curCol != 7 {
		t.Fatal("lost shell state")
	}
	s.Feed([]byte("\x1b[999999999999999999999C界"))
	s.resize(1, 1)
	s.Feed([]byte("中"))
}
func TestServiceWindow(t *testing.T) {
	a := newTestApp(t)
	id, err := server.Create("demo", "localhost", 22, "user", "sample", "", "password", "ssh", 0)
	if err != nil {
		t.Fatal(err)
	}
	err = a.Client.Post("/api/service-stats", statItem{ServerID: id, Name: "MySQL", Host: "localhost", Port: 3306, Remark: "数据库"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	a.statsTarget = newTerminalTab("a", id, "示例", "", "/", nil)
	show := ui.NewTester(a.statsView, 1180, 640)
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		show.Frame()
		if show.HasExactText("MySQL") {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if !show.HasExactText("置顶") || !show.HasExactText("MySQL") {
		t.Fatal(show.Texts())
	}
	if err := show.Click("编辑"); err != nil {
		t.Fatal(err)
	}
	show.Frame()
	if !show.HasExactText("编辑") || !show.HasExactText("保存") || !show.HasExactText("取消") {
		t.Fatal(show.Texts())
	}
}
