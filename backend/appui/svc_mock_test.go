package appui

import (
	"crypto/ed25519"
	"crypto/rand"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"z-ssh-mygo/backend/internal/server"
)

// serveSystemdSSH 模拟 SSH 服务：返回 systemd 服务列表，供服务管理窗口测试。
func serveSystemdSSH(conn net.Conn, config *ssh.ServerConfig) {
	defer conn.Close()
	c, channels, reqs, err := ssh.NewServerConn(conn, config)
	if err != nil {
		return
	}
	defer c.Close()
	go ssh.DiscardRequests(reqs)
	for incoming := range channels {
		ch, rs, err := incoming.Accept()
		if err != nil {
			return
		}
		go func() {
			defer ch.Close()
			for r := range rs {
				switch r.Type {
				case "subsystem":
					r.Reply(true, nil)
					s := sftp.NewRequestServer(ch, sftp.InMemHandler())
					defer s.Close()
					_ = s.Serve()
					return
				case "exec":
					var payload struct{ Command string }
					_ = ssh.Unmarshal(r.Payload, &payload)
					var out string
					switch {
					case strings.Contains(payload.Command, "systemctl list-units"):
						out = `[{"unit":"nginx.service","load":"loaded","active":"active","sub":"running","description":"A high performance web server and a reverse proxy server"},{"unit":"mysql.service","load":"loaded","active":"failed","sub":"failed","description":"MySQL Database Server"},{"unit":"redis.service","load":"loaded","active":"inactive","sub":"dead","description":"Redis persistent key-value database"},{"unit":"docker.service","load":"loaded","active":"active","sub":"running","description":"Docker Application Container Engine"}]`
					case strings.Contains(payload.Command, "systemctl show"):
						out = "Id=nginx.service\nFragmentPath=/etc/systemd/system/nginx.service\n\nId=mysql.service\nFragmentPath=/etc/systemd/system/mysql.service\n\nId=redis.service\nFragmentPath=/etc/systemd/system/redis.service\n\nId=docker.service\nFragmentPath=/etc/systemd/system/docker.service\n"
					}
					r.Reply(true, nil)
					io.WriteString(ch, out)
					ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Code uint32 }{0}))
					return
				case "shell":
					r.Reply(true, nil)
					go io.Copy(io.Discard, ch)
					io.WriteString(ch, "stdout\r\n")
					io.WriteString(ch.Stderr(), "stderr\r\n")
				case "pty-req", "window-change":
					r.Reply(true, nil)
				default:
					r.Reply(false, nil)
					return
				}
			}
		}()
	}
}

func TestServiceDialogWithData(t *testing.T) {
	a := newTestApp(t)
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(key)
	if err != nil {
		t.Fatal(err)
	}
	config := &ssh.ServerConfig{NoClientAuth: true}
	config.AddHostKey(signer)
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go serveSystemdSSH(conn, config)
		}
	}()
	id, err := server.Create("demo-svc", "127.0.0.1", ln.Addr().(*net.TCPAddr).Port, "user", "sample", "", "password", "ssh", 0)
	if err != nil {
		t.Fatal(err)
	}
	show := ui.NewTester(func() {
		a.post = ui.Current().Post
		applyTheme(ui.Current(), "light")
		ui.Column().Style(rootCol).Children(func() { a.tabBar() })
	}, 1280, 720)
	show.Frame()
	a.openTerminalTab(id, "demo-svc")
	if !waitText(t, show, "信任并连接", 5*time.Second) {
		t.Fatal(show.Texts())
	}
	if err := show.Click("信任并连接"); err != nil {
		t.Fatal(err)
	}
	show.Frame()
	tab := a.TerminalTabs.Peek()[0]
	defer a.closeTerminalTab(tab.ID)

	// 等待连接就绪
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		show.Frame()
		if tab.Status.Peek() == "connected" && tab.listedDir != "" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if tab.Status.Peek() != "connected" {
		t.Fatalf("not connected: %s", tab.Status.Peek())
	}

	// 在测试窗口中直接渲染服务管理对话框
	open := ui.NewSignal(true)
	view := ui.NewTester(func() {
		a.post = ui.Current().Post
		applyTheme(ui.Current(), "light")
		ui.Column().Style(rootCol).Children(func() {
			ui.Dialog(open, func(panel ui.Element) { serviceManageDialog(a, tab, panel) })
		})
	}, 1280, 720)
	// 等待数据加载完成
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		view.Frame()
		if view.HasExactText("nginx.service") && view.HasExactText("启动") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	for _, label := range []string{"nginx.service", "mysql.service", "redis.service", "docker.service", "运行中", "已停止", "失败", "重启", "启动", "停止", "描述"} {
		if !view.HasExactText(label) {
			t.Fatalf("missing %s in %v", label, view.Texts())
		}
	}
	// 状态筛选：点击「失败」后只剩 mysql.service
	if err := view.Click("失败"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !view.HasExactText("mysql.service") || view.HasExactText("nginx.service") {
		t.Fatalf("filter failed: %v", view.Texts())
	}
	// 搜索：输入 redis
	if err := view.Click("全部"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if err := view.Focus("搜索服务名、地址、描述…"); err != nil {
		t.Fatal(err)
	}
	view.Type("redis")
	view.Frame()
	if !view.HasExactText("redis.service") || view.HasExactText("docker.service") {
		t.Fatalf("search failed: %v", view.Texts())
	}
	// 清空搜索后重试重启确认
	if err := view.Click("清除搜索"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		view.Frame()
		if view.HasExactText("docker.service") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := view.Click("重启"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if !view.HasExactText("确认重启") {
		t.Fatalf("confirm missing: %v", view.Texts())
	}
}
