package appui

import (
	"crypto/ed25519"
	"crypto/rand"
	"image/png"
	"net"
	"os"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"golang.org/x/crypto/ssh"
	"z-ssh-mygo/backend/internal/server"
)

func TestZZShotService(t *testing.T) {
	out := os.Getenv("ZLINK_SVC_SHOT")
	if out == "" {
		t.Skip("skip")
	}
	a := newTestApp(t)
	_, key, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(key)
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
	id, err := server.Create("demo", "127.0.0.1", ln.Addr().(*net.TCPAddr).Port, "u", "p", "", "password", "ssh", 0)
	if err != nil {
		t.Fatal(err)
	}
	base := ui.NewTester(func() {
		a.post = ui.Current().Post
		applyTheme(ui.Current(), "light")
		ui.Column().Style(rootCol).Children(func() { a.tabBar() })
	}, 1280, 720)
	base.Frame()
	a.openTerminalTab(id, "demo")
	tab := a.TerminalTabs.Peek()[0]
	defer a.closeTerminalTab(tab.ID)
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		base.Frame()
		if tab.Status.Peek() == "connected" && tab.listedDir != "" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	open := ui.NewSignal(true)
	view := ui.NewTester(func() {
		a.post = ui.Current().Post
		applyTheme(ui.Current(), "light")
		ui.Column().Style(rootCol).Children(func() {
			ui.Dialog(open, func(panel ui.Element) { serviceManageDialog(a, tab, panel) })
		})
	}, 1280, 720)
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		view.Frame()
		if view.HasExactText("nginx.service") && view.HasExactText("启动") {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	view.Frame()
	for _, lbl := range []string{"服务名", "服务地址", "描述", "状态", "操作"} {
		if r, ok := view.Find(lbl); ok {
			t.Logf("%s = %+v ok=%v", lbl, r, ok)
		} else {
			t.Logf("%s NOT FOUND", lbl)
		}
	}
	for _, lbl := range []string{"docker.service", "nginx.service"} {
		if r, ok := view.Find(lbl); ok {
			t.Logf("%s = %+v ok=%v", lbl, r, ok)
		}
	}
	view.Frame()
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, view.Image()); err != nil {
		t.Fatal(err)
	}
}
