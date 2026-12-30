package appui

import (
	"github.com/egoist/mygo/ui"

	"testing"
	"z-ssh-mygo/backend/internal/terminal"
)

func TestRestoreNestedGroup(t *testing.T) {
	a := newTestApp(t)
	a.applyGroups([]GroupItem{{1, "生产", 0}, {2, "网站", 1}})
	a.selectGroup(2)
	b := NewApp(terminal.NewManager())
	b.applyGroups([]GroupItem{{1, "开发", 0}, {2, "网站", 1}, {3, "生产", 0}, {4, "网站", 3}})
	if b.GroupFilter.Peek() != 4 {
		t.Fatal("wrong child", b.GroupFilter.Peek())
	}
	c := NewApp(terminal.NewManager())
	if c.GroupFilter.Peek() != 4 {
		t.Fatal("new id not saved")
	}
	c.applyGroups([]GroupItem{{1, "开发", 0}, {2, "网站", 1}})
	if c.GroupFilter.Peek() != 0 || NewApp(terminal.NewManager()).GroupFilter.Peek() != 0 {
		t.Fatal("deleted selection retained")
	}
}
func TestImportTabsCentered(t *testing.T) {
	a := newTestApp(t)
	a.ImportDialog.Set(true)
	tt := ui.NewTester(func() { importExportDialog(a) }, 1000, 640)
	defer tt.Close()
	for _, label := range []string{"导入", "导出"} {
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		l, ok := tt.Find("导出")
		r, found := tt.Find("导入")
		if delta := (l.X+l.W/2+r.X+r.W/2)/2 - 500; !ok || !found || delta < -1 || delta > 1 {
			t.Errorf("offset=%v %v %v", delta, l, r)
		}
	}
}
func TestConnectedWorkspace(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("a", 1, "杭州生产环境 · 网站服务器 01 - long-server-name.example.com", "", "/data/services", nil)
	tab.AuthMethod.Set("password")
	tab.Files.Set([]FileItem{{Name: "config", IsDir: true}, {Name: "logs", IsDir: true}, {Name: "public", IsDir: true}, {Name: "docker-compose.yml", Size: 2356}, {Name: "app-release-2026-11-22-server-linux-amd64.tar.gz", Size: 73444222}})
	tab.Selected.Set(tab.Files.Peek()[3].Key())
	tab.feed([]byte("Welcome to Ubuntu 24.04 LTS\r\n\r\nuser@web:~$ ls\r\nconfig    logs    public    docker-compose.yml\r\nuser@web:~$ "))
	for _, w := range []float32{876, 1240} {
		tt := ui.NewTester(func() { a.post = ui.Current().Post; a.terminalView(tab) }, w, 552)
		tt.Frame()
		for _, label := range []string{"已连接", "重连", "清屏", "常用工具", "上传公钥", "隐藏文件", "远程文件", "批量下载"} {
			if r, ok := tt.Find(label); !ok || r.X < 0 || r.X+r.W > w {
				t.Errorf("%s %v", label, r)
			}
		}
		status, _ := tt.Find("已连接")
		reconnect, _ := tt.Find("重连")
		clear, _ := tt.Find("清屏")
		if gap := reconnect.X - status.X - status.W; gap < 0 || gap > 22 || clear.X-reconnect.X-reconnect.W > 10 || clear.Y != reconnect.Y {
			t.Errorf("toolbar spacing at %v: %v %v %v", w, status, reconnect, clear)
		}
		tab.FileFilter.Set("missing")
		tt.Frame()
		if !tt.HasExactText("没有匹配的文件") {
			t.Error(tt.Texts())
		}
		if err := tt.Click("清除筛选"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasExactText("docker-compose.yml") {
			t.Fatal("missing file after reset")
		}
		tt.Close()
	}
}
