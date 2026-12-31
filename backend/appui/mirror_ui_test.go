package appui

import (
	"errors"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

func TestPullModes(t *testing.T) {
	a := newTestApp(t)
	v := ui.NewTester(func() {
		a.post = ui.Current().Post
		applyTheme(ui.Current(), "light")
		showPullTest(a, "https://mirror.example.org\nhttps://test.example.com\nhttps://slow.example.net", []string{"https://mirror.example.org", "https://test.example.com"}, func(name, url string) (terminal.DockerPullTestResult, error) {
			if url == "https://test.example.com" {
				return terminal.DockerPullTestResult{DurationMS: 3250, Message: "连接超时，请检查镜像源地址或网络连接。"}, nil
			}
			return terminal.DockerPullTestResult{OK: true, DurationMS: 637, Message: "拉取成功"}, nil
		})
	}, 1100, 680)
	v.Frame()
	v.Frame()

	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err, v.Texts())
		}
		v.Frame()
	}
	click("逐个测试镜像源")
	click("逐个测试")
	for limit := time.Now().Add(time.Second); !v.HasExactText("进度 3 / 3") && time.Now().Before(limit); {
		v.Frame()
		time.Sleep(time.Millisecond)
	}

	if !v.HasExactText("成功 2") || !v.HasExactText("失败 1") || !v.HasExactText("3.25 s") {
		t.Fatal(v.Texts())
	}
	click("测试镜像拉取")
	if !v.HasExactText("尚未开始测试") {
		t.Fatal(v.Texts())
	}
	click("开始测试")
	for limit := time.Now().Add(time.Second); !v.HasExactText("拉取成功") && time.Now().Before(limit); {
		v.Frame()
		time.Sleep(time.Millisecond)
	}
	if !v.HasExactText("拉取成功") {
		t.Fatal(v.Texts())
	}
	click("关闭弹窗")
}

func TestMirrorEditor(t *testing.T) {
	a := newTestApp(t)
	m := terminal.DockerMirrorInfo{DockerInstalled: true, ConfigPath: "/etc/docker/daemon.json", ConfigExists: true, ConfigReadable: true, ConfigValid: true, RegistryMirrors: []string{"https://a.example.org"}, EffectiveMirrors: []string{"https://a.example.org", "https://b.example.org"}, OtherKeys: []string{"log-driver", "data-root"}, RawConfig: `{"log-driver":"json-file"}`}
	edit := ui.NewSignal("https://a.example.org\nhttps://b.example.org")
	open := ui.NewSignal(true)
	v := ui.NewTester(func() {
		a.post = ui.Current().Post
		applyTheme(ui.Current(), "light")
		tab := ui.NewSignal(3)
		dialogWithClose(open, func(panel ui.Element) {
			dialogFrameSwitchTool(panel, "Docker 管理", tab, []string{"Compose 管理", "服务管理", "镜像管理", "镜像源", "镜像拉取"}, func() {
				mirrorSettings(a, "test", ui.NewSignalFunc(m, nil), edit, ui.NewSignal(false), ui.NewSignal(true), ui.NewSignal(""), func() {}, func(bool) {})
			}, nil)
		})
	}, 1080, 640)
	v.Frame()
	v.Frame()

	if !v.HasExactText("未保存") {
		t.Fatal(v.Texts())
	}
	if err := v.Click("还原"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if mirrorDirty(edit.Peek(), m) {
		t.Fatal(edit.Peek())
	}
	if err := v.Click("配置原文"); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if !v.HasExactText(m.RawConfig) {
		t.Fatal(v.Texts())
	}
}

func TestFileIconsAndHelp(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("a", 1, "demo", "", "/", nil)
	files := []FileItem{{Name: "workspace", IsDir: true}, {Name: "current", IsDir: true, IsSymlink: true, LinkTarget: "/srv/release"}, {Name: "docker-compose.yml"}, {Name: "my.conf"}, {Name: "access.log.1"}, {Name: "test.tar.gz"}, {Name: "run.sh"}, {Name: "main.go"}, {Name: "cert.pem"}, {Name: "database.sqlite"}, {Name: "logo.png"}, {Name: "file.txt"}}
	tab.Files.Set(files)
	v := ui.NewTester(func() {
		a.post = ui.Current().Post
		applyTheme(ui.Current(), "light")
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() { filePanelView(a, tab) })
	}, 380, 645)
	v.Frame()
	if v.HasExactText("拖拽上传 · 双击打开 · 右键更多操作") {
		t.Fatal("help always visible")
	}
	if err := v.Hover("文件操作提示"); err != nil {
		t.Fatal(err)
	}
	v.Advance(time.Second)
	v.Frame()

	if !v.HasExactText("拖拽上传 · 双击打开 · 右键更多操作") {
		t.Fatal("tooltip missing", v.Texts())
	}
	if remoteSymbol(files[1]).label != "文件夹" || remoteSymbol(files[2]).label != "Docker 配置" || remoteSymbol(files[4]).label != "日志文件" || remoteSymbol(files[5]).label != "压缩包" {
		t.Fatal("file types")
	}
}

func TestPullStopAfterCurrent(t *testing.T) {
	a := newTestApp(t)
	release := make(chan struct{})
	requests := make(chan string, 3)
	v := ui.NewTester(func() {
		a.post = ui.Current().Post
		showPullTest(a, "https://a.example.org\nhttps://b.example.org", nil, func(image, url string) (terminal.DockerPullTestResult, error) {
			requests <- url
			<-release
			return terminal.DockerPullTestResult{}, errors.New("连接失败")
		})
	}, 720, 620)
	v.Frame()
	v.Frame()
	for _, label := range []string{"逐个测试镜像源", "逐个测试", "停止"} {
		if err := v.Click(label); err != nil {
			close(release)
			t.Fatal(err, v.Texts())
		}
		v.Frame()
	}
	close(release)
	for limit := time.Now().Add(time.Second); !v.HasExactText("已跳过") && time.Now().Before(limit); {
		v.Frame()
		time.Sleep(time.Millisecond)
	}
	if !v.HasExactText("已跳过") || len(requests) != 1 {
		t.Fatal(v.Texts())
	}
}
