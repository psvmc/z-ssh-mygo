package appui

import (
	"github.com/egoist/mygo/ui"

	"strings"
	"testing"
	"time"
	"z-ssh-mygo/backend/internal/connlog"
)

func TestConnectionLogsDialog(t *testing.T) {
	a := newTestApp(t)
	msg := "连接超时，无法连接至远程主机，请检查网络状态。" + strings.Repeat("详细消息 ", 10)
	connlog.Add(1, "开发服务器", "192.168.0.5:22", "ssh", "success", "内置终端已连接")
	connlog.Add(2, "测试服务器", "192.168.0.6:3389", "rdp", "failed", msg)
	a.Servers.Set([]ServerItem{{ID: 1, Name: "开发服务器"}, {ID: 2, Name: "测试服务器"}})
	a.openLogsDialog()
	tt := ui.NewTester(func() { a.post = ui.Current().Post; registerLogsDialog(a) }, 900, 560)
	defer tt.Close()
	check := func(label string) {
		t.Helper()
		if !waitText(t, tt, label, 2*time.Second) {
			t.Fatalf("missing %s %v", label, tt.Texts())
		}
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
	}
	check("显示 2 / 2 条")
	check("成功 1")
	check("失败 1")
	check("服务器 / 地址")
	check("测试服务器")
	check("192.168.0.6:3389")
	click("全部状态")
	click("失败")
	check("显示 1 / 2 条")
	click("日志详情")
	check("复制消息")

	click("复制消息")
	if tt.Clipboard() != msg {
		t.Fatal("incomplete log message")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Focus("搜索服务器、地址、协议或消息"); err != nil {
		t.Fatal(err)
	}
	tt.Type("absent")
	tt.Frame()
	check("没有匹配的连接记录")
	click("重置筛选")
	check("显示 2 / 2 条")
	click("全部服务器")
	click("测试服务器")
	check("显示 1 / 1 条")
	click("清空日志")
	check("确定清空服务器「测试服务器」的全部连接日志吗？")
	click("取消")
	if logs, err := connlog.List(0); err != nil || len(logs) != 2 {
		t.Fatal("cancel should preserve logs", err)
	}
}
