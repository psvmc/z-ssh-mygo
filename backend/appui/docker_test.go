package appui

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"time"
	"z-ssh-mygo/backend/internal/server"
	"z-ssh-mygo/backend/internal/settings"
)

func TestDockerPortSummary(t *testing.T) {
	for _, tc := range []struct {
		raw, label string
		published  bool
		extra      int
	}{
		{"", "", false, 0},
		{"3306/tcp", "3306/tcp", false, 0},
		{"0.0.0.0:8080->80/tcp, [::]:8080->80/tcp, 443/tcp", "8080 → 80", true, 1},
		{"53/tcp, 127.0.0.1:5353->53/udp", "5353 → 53/udp", true, 1},
		{"*:9000->80/tcp, *:9000->80/udp", "9000 → 80", true, 1},
		{"0.0.0.0:8000-8002->80-82/tcp, :::8000-8002->80-82/tcp", "8000-8002 → 80-82", true, 0},
	} {
		label, published, extra := dockerPortSummary(tc.raw)
		if label != tc.label || published != tc.published || extra != tc.extra {
			t.Errorf("%q: got %q, %v, +%d", tc.raw, label, published, extra)
		}
	}
}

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
	check(toolByID("docker").Title)
	if show.HasExactText("关闭") {
		t.Fatal("obsolete close button")
	}
	click("选择文件夹")
	check("选择此文件夹")
	click("取消")
	click("服务管理")
	click("镜像管理")
	check("自动清理")
	check("刷新")
	click("自动清理")
	check("清理构建缓存")
	click("取消")
	mirrors, hasMirrors := show.Find("镜像源")
	pull, hasPull := show.Find("镜像拉取")
	if !hasMirrors || !hasPull || mirrors.X+mirrors.W > pull.X {
		t.Fatalf("unexpected tab order: %v %v", mirrors, pull)
	}
	click("镜像拉取")
	check("基础系统")
	check("alpine:3.22")
	click("镜像源")
	check("推荐镜像源")
	click("测试拉取")
	check("逐个测试镜像源")
	click("逐个测试镜像源")
	check("填入推荐源")
}
func TestDockerMapping(t *testing.T) {
	if len(dockerCatalog) != 23 || !dockerRunning(dockerService{Kind: "swarm", Status: "2/3"}) || dockerRunning(dockerService{Status: "Exited"}) {
		t.Fatal("Docker state")
	}
	for status, want := range map[string]string{
		"stopped": "Start,Down,Build",
		"up":      "Down,Stop,Build",
		"partial": "Down,Stop,Build",
		"down":    "试运行,UP,Build",
		"unknown": "试运行,UP,Down,Start,Stop,Build",
	} {
		if got := strings.Join(composeActions(status), ","); got != want {
			t.Errorf("%s: got %s, want %s", status, got, want)
		}
	}
	cmd := composeCommand("/srv/my app/it's.yaml", "UP")
	if !strings.Contains(cmd, "cd -- '/srv/my app'") || !strings.Contains(cmd, "'it'\\''s.yaml' up -d") || composeCommand("/test", "invalid") != "" {
		t.Fatal(cmd)
	}
	if len(mirrorLines("a\nb\n a , b")) != 2 {
		t.Fatal("mirror list")
	}
}

func TestComposeRootAutosave(t *testing.T) {
	a := newTestApp(t)
	id, err := server.Create("test", "localhost", 22, "user", "sample", "", "password", "ssh", 0)
	if err != nil {
		t.Fatal(err)
	}
	const key = "localhost:22:user"
	if err := settings.SetComposeRoot(key, "/srv/old"); err != nil {
		t.Fatal(err)
	}
	if err := settings.SetComposeRoot("localhost:22:other", "/other"); err != nil {
		t.Fatal(err)
	}
	open := ui.NewSignal(true)
	var root *ui.Signal[string]
	tt := ui.NewTester(func() {
		a.post = ui.Current().Post
		dialogWithClose(open, func(panel ui.Element) {
			root, _ = composeRootSetting(a, id)
			ui.TextInput(root)
		})
	}, 900, 560)
	if root.Peek() != "/srv/old" {
		t.Fatal(root.Peek())
	}
	root.Set("/srv/new/")
	tt.Frame()
	tt.Advance(time.Second)
	check := func(want string) {
		t.Helper()
		if got, err := settings.GetComposeRoot(key); err != nil || got != want {
			t.Fatalf("got %q, want %q, err %v", got, want, err)
		}
	}
	check("/srv/new")
	for _, v := range []string{"", "relative"} {
		root.Set(v)
		tt.Frame()
		tt.Advance(time.Second)
		check("/srv/new")
	}
	root.Set("/data/compose")
	tt.Frame()
	open.Set(false)
	tt.Frame()
	check("/data/compose")
	open.Set(true)
	tt.Frame()
	if root.Peek() != "/data/compose" {
		t.Fatal(root.Peek())
	}
	if got, err := settings.GetComposeRoot("localhost:22:other"); err != nil || got != "/other" {
		t.Fatal(got, err)
	}
}
