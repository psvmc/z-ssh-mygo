package appui

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestDockerTabs(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("tab", 1, "测试", "", "/", nil)
	open := ui.NewSignal(true)
	show := ui.NewTester(func() {
		a.post = ui.Current().Post
		ui.Dialog(open, func(panel ui.Element) { dockerManageDialog(a, tab, panel) })
	}, 1280, 720)
	show.Frame()
	check := func(label string) {
		t.Helper()
		show.Frame()
		if !show.HasExactText(label) {
			t.Fatalf("missing %s %v", label, show.Texts())
		}
	}
	click := func(label string) {
		t.Helper()
		if err := show.Click(label); err != nil {
			t.Fatal(err)
		}
		show.Frame()
	}
	check("选择文件夹")
	click("选择文件夹")
	check("选择此文件夹")
	click("取消")
	click("服务管理")
	click("镜像管理")
	check("自动清理")
	click("自动清理")
	check("清理构建缓存")
	click("取消")
	click("镜像拉取")
	check("基础系统")
	check("alpine:3.20")
	click("镜像源")
	check("推荐镜像源")
	click("测试拉取")
	check("逐个测试镜像源")
	click("逐个测试镜像源")
	check("填入推荐源")
}
func TestDockerMapping(t *testing.T) {
	if len(dockerCatalog) != 30 || !dockerRunning(dockerService{Kind: "swarm", Status: "2/3"}) || dockerRunning(dockerService{Status: "Exited"}) {
		t.Fatal("Docker state")
	}
	if got := strings.Join(composeActions("up"), ","); got != "Down,Stop,Build" {
		t.Fatal(got)
	}
	cmd := composeCommand("/srv/my app/it's.yaml", "UP")
	if !strings.Contains(cmd, "cd -- '/srv/my app'") || !strings.Contains(cmd, "'it'\\''s.yaml' up -d") || composeCommand("/test", "invalid") != "" {
		t.Fatal(cmd)
	}
	if len(mirrorLines("a\nb\n a , b")) != 2 {
		t.Fatal("mirror list")
	}
}
