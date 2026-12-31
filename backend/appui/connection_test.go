package appui

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"z-ssh-mygo/backend/internal/server"
)

// 本机测试只回显固定文本，SFTP 使用内存目录，不执行任何命令。
func serveTestSSH(conn net.Conn, config *ssh.ServerConfig) {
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
					case strings.Contains(payload.Command, "docker container inspect --format '{{json .Config.Labels}}'") && strings.Contains(payload.Command, "4123456789ab"):
						out = `{"com.docker.compose.project":"demo","region":"East,1=2","empty":""}`
					case strings.Contains(payload.Command, "docker ps -a --format"):
						out = "4123456789ab\tdemo-api\talpine:3.20\tUp 3 hours\t0.0.0.0:80->80/tcp\t2026-01-01 08:00:00 +0000 UTC\n5123456789ab\tdemo-db\tpostgres:18\tExited (0)\t\t2026-01-01 09:00:00 +0000 UTC\n"
					case strings.Contains(payload.Command, "docker images --format"):
						out = "1123456789ab\talpine\t3.20\t8MB\t2026-01-01 08:00:00 +0000 UTC\n2123456789ab\tredis\t7.4\t110MB\t2026-02-01 08:00:00 +0000 UTC\n"
					case strings.Contains(payload.Command, "docker version"), strings.Contains(payload.Command, "docker service"), strings.Contains(payload.Command, "docker stats"), strings.Contains(payload.Command, "docker inspect"):
					default:
						r.Reply(false, nil)
						return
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

func TestLocalSSHReconnect(t *testing.T) {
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
	done := make(chan struct{}, 2)
	go func() {
		for i := 0; i < 2; i++ {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { serveTestSSH(conn, config); done <- struct{}{} }()
		}
	}()
	id, err := server.Create("demo", "127.0.0.1", ln.Addr().(*net.TCPAddr).Port, "user", "sample", "", "password", "ssh", 0)
	if err != nil {
		t.Fatal(err)
	}
	dockerOpen := ui.NewSignal(false)
	show := ui.NewTester(func() {
		a.post = ui.Current().Post
		a.tabBar()
		ui.Dialog(dockerOpen, func(panel ui.Element) { dockerManageDialog(a, a.TerminalTabs.Peek()[0], panel) })
	}, 1280, 720)
	show.Frame()
	a.openTerminalTab(id, "demo")
	if !waitText(t, show, "信任并连接", 5*time.Second) {
		t.Fatal(show.Texts())
	}
	if err := show.Click("信任并连接"); err != nil {
		t.Fatal(err)
	}
	show.Frame()
	tab := a.TerminalTabs.Peek()[0]
	defer a.closeTerminalTab(tab.ID)
	waitReady := func() {
		t.Helper()
		var out strings.Builder
		for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
			show.Frame()
			out.Reset()
			for _, line := range tab.Screen.lines {
				for _, cell := range line {
					if cell.r > 0 {
						out.WriteRune(cell.r)
					}
				}
			}
			if tab.Status.Peek() == "connected" && tab.listedDir != "" && strings.Contains(out.String(), "stdout") && strings.Contains(out.String(), "stderr") {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("status=%s dir=%q output=%q view=%v", tab.Status.Peek(), tab.listedDir, out.String(), show.Texts())
	}
	waitReady()
	checkMixedUpload(t, a, tab, show)
	t.Run("install local public key", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("USERPROFILE", home)
		t.Setenv("HOME", home)
		if actual, err := os.UserHomeDir(); err != nil || actual != home {
			t.Fatal("expected isolated SSH home")
		}
		for i := 0; i < 2; i++ {
			var reply struct{ Generated, Already bool }
			if err := a.Client.Post(withQuery("/api/ssh/install-pubkey", map[string]string{"session_id": tab.SessionID}), nil, &reply); err != nil {
				t.Fatal(err)
			}
			if reply.Generated != (i == 0) || reply.Already != (i == 1) {
				t.Fatalf("upload %d: %+v", i, reply)
			}
		}
	})
	dockerOpen.Set(true)
	show.Frame()
	if err := show.Click("服务管理"); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		show.Frame()
		if show.HasExactText("demo-api") {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	for _, label := range []string{"demo-api", "demo-db", "80 → 80", "重启", "停止", "启动", "删除", "内存"} {
		if !show.HasExactText(label) {
			t.Fatal(label, show.Texts())
		}
	}
	if err := show.Click("查看标签"); err != nil {
		t.Fatal(err)
	}
	if !waitText(t, show, "com.docker.compose.project", 4*time.Second) || !show.HasExactText("（空值）") {
		t.Fatal(show.Texts())
	}
	if err := show.Focus("搜索标签键或值"); err != nil {
		t.Fatal(err)
	}
	show.Type("east")
	show.Frame()
	if show.HasExactText("com.docker.compose.project") || !show.HasExactText("region") {
		t.Fatal(show.Texts())
	}
	for label, want := range map[string]string{"复制键": "region", "复制值": "East,1=2"} {
		if err := show.Click(label); err != nil || show.Clipboard() != want {
			t.Fatal(label, err)
		}
	}
	if err := show.Click("复制全部 JSON"); err != nil || !strings.Contains(show.Clipboard(), "com.docker.compose.project") {
		t.Fatal(err)
	}
	show.Key(0, ui.KeyEscape)
	show.Frame()
	if err := show.Click("镜像管理"); err != nil {
		t.Fatal(err)
	}
	show.Frame()
	for _, label := range []string{"alpine:3.20", "redis:7.4", "使用中", "删除"} {
		if !show.HasExactText(label) {
			t.Fatal(label, show.Texts())
		}
	}
	if err := show.Click("镜像拉取"); err != nil {
		t.Fatal(err)
	}
	show.Frame()
	if !show.HasExactText("本地已有") {
		t.Fatal(show.Texts())
	}
	dockerOpen.Set(false)
	show.Frame()
	old := tab.SessionID
	a.reconnectTerminal(tab)
	waitReady()
	if tab.SessionID == old {
		t.Fatal("session not replaced")
	}
	a.closeTerminalTab(tab.ID)
	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("connection not closed")
		}
	}
}

func checkMixedUpload(t *testing.T, a *App, tab *TerminalTab, show *ui.Tester) {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"web/assets", "web/空目录"} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0755); err != nil {
			t.Fatal(err)
		}
	}
	files := map[string]string{"readme.txt": "hello", "web/index.html": "demo", "web/assets/中文 名.txt": "content", "web/empty.txt": ""}
	for rel, data := range files {
		if err := os.WriteFile(filepath.Join(dir, rel), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	target := tab.listedDir
	tab.uploadPaths(a, []string{filepath.Join(dir, "readme.txt"), filepath.Join(dir, "web")})
	task := tab.Tasks.Peek()[0]
	for end := time.Now().Add(5 * time.Second); !task.finished.Peek() && time.Now().Before(end); {
		show.Frame()
		time.Sleep(time.Millisecond)
	}
	if !task.finished.Peek() || task.total != 7 || task.progress.Peek().processed != 7 || len(task.failures) != 0 {
		t.Fatalf("upload %v / %d: %v", task.progress.Peek(), task.total, task.failures)
	}
	for rel, want := range files {
		r, _, err := a.SSH.DownloadFile(tab.SessionID, path.Join(target, rel))
		if err != nil {
			t.Fatal(rel, err)
		}
		got, err := io.ReadAll(r)
		r.Close()
		if err != nil || string(got) != want {
			t.Fatalf("%s: %q, %v", rel, got, err)
		}
	}
	if list, _, err := a.SSH.ListDir(tab.SessionID, path.Join(target, "web/空目录")); err != nil || len(list) != 0 {
		t.Fatal("empty directory", list, err)
	}
	// 再次上传到同名目录，单个源文件缺失不影响其他项目。
	dest := path.Join(target, "web")
	tab.Path.Set(dest)
	tab.listedDir = dest
	if err := os.WriteFile(filepath.Join(dir, "web", "index.html"), []byte("updated"), 0600); err != nil {
		t.Fatal(err)
	}
	tab.uploadPaths(a, []string{filepath.Join(dir, "missing.txt"), filepath.Join(dir, "web")})
	retry := tab.Tasks.Peek()[0]
	for end := time.Now().Add(5 * time.Second); !retry.finished.Peek() && time.Now().Before(end); {
		show.Frame()
		time.Sleep(time.Millisecond)
	}
	if !retry.finished.Peek() || retry.progress.Peek().processed != retry.total || len(retry.failures) != 1 || !strings.Contains(retry.failures[0], "missing.txt") {
		t.Fatalf("retry %v / %d: %v", retry.progress.Peek(), retry.total, retry.failures)
	}
	r, _, err := a.SSH.DownloadFile(tab.SessionID, path.Join(dest, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(r)
	r.Close()
	if err != nil || string(got) != "updated" {
		t.Fatalf("retry: %q %v", got, err)
	}
	// 中断覆盖时保留原文件，随后将多个选中项下载到同一目录。
	reader, writer := io.Pipe()
	go func() { _, _ = writer.Write([]byte("partial")); _ = writer.CloseWithError(io.ErrUnexpectedEOF) }()
	defer reader.Close()
	if err := a.SSH.UploadFile(tab.SessionID, dest, "index.html", reader, ""); err == nil {
		t.Fatal("interrupted upload succeeded")
	}
	batch := t.TempDir()
	_, cancelErr := a.SSH.DownloadInBatch(tab.SessionID, path.Join(target, "readme.txt"), batch, func(_ string, n, _ int64) error {
		if n > 0 {
			return context.Canceled
		}
		return nil
	})
	if !errors.Is(cancelErr, context.Canceled) {
		t.Fatal("cancel download", cancelErr)
	}
	if _, err := os.Stat(filepath.Join(batch, "readme.txt")); !os.IsNotExist(err) {
		t.Fatal("partial download retained")
	}
	var bytes int64
	for _, name := range []string{"readme.txt", "web"} {
		_, err := a.SSH.DownloadInBatch(tab.SessionID, path.Join(target, name), batch, func(_ string, written, total int64) error {
			if written == total {
				bytes += written
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if bytes == 0 {
		t.Fatal("missing progress")
	}
	for rel, want := range map[string]string{"readme.txt": "hello", "web/index.html": "updated"} {
		if b, err := os.ReadFile(filepath.Join(batch, rel)); err != nil || string(b) != want {
			t.Fatalf("%s: %q %v", rel, b, err)
		}
	}
	tab.Path.Set(target)
	tab.listedDir = target
	tab.TaskOpen.Set(false)

	// 进入新目录后文件名筛选应被清空（参考 useRemoteFiles：remotePath 变化时重置 fileListFilter）。
	tab.FileFilter.Set("index")
	tab.Path.Set(dest)
	tab.refreshFiles(a)
	for end := time.Now().Add(4 * time.Second); time.Now().Before(end); {
		show.Frame()
		if tab.listedDir == dest && tab.FileFilter.Peek() == "" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if tab.listedDir != dest || tab.FileFilter.Peek() != "" {
		t.Fatalf("filter should be cleared after entering %s: listed=%q filter=%q", dest, tab.listedDir, tab.FileFilter.Peek())
	}
	if len(tab.filteredFiles()) == 0 {
		t.Fatal("files should show after clearing filter")
	}
	tab.Path.Set(target)
	tab.listedDir = target
	tab.refreshFiles(a)
	// 同一目录刷新不应清空筛选
	tab.FileFilter.Set("web")
	tab.refreshFiles(a)
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		show.Frame()
		if tab.listedDir == target && tab.fileMessage.Peek() == "" {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if tab.FileFilter.Peek() != "web" {
		t.Fatalf("same-dir refresh cleared filter: %q", tab.FileFilter.Peek())
	}
	tab.FileFilter.Set("")
}
