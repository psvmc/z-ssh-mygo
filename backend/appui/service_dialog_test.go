package appui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestServiceFilterAndSort(t *testing.T) {
	list := []serviceItem{
		{Name: "nginx.service", Address: "/usr/lib/systemd/system/nginx.service", State: "running", Description: "Nginx web server"},
		{Name: "mysql.service", Address: "/etc/systemd/system/mysql.service", State: "failed", Description: "MySQL database"},
		{Name: "redis.service", Address: "/etc/systemd/system/redis.service", State: "stopped", Description: "Redis cache"},
	}
	if got := filterServices(list, "all", ""); len(got) != 3 {
		t.Fatalf("all=%d", len(got))
	}
	if got := filterServices(list, "running", ""); len(got) != 1 || got[0].Name != "nginx.service" {
		t.Fatalf("running=%v", got)
	}
	if got := filterServices(list, "failed", ""); len(got) != 1 || got[0].Name != "mysql.service" {
		t.Fatalf("failed=%v", got)
	}
	if got := filterServices(list, "all", "database"); len(got) != 1 || got[0].Name != "mysql.service" {
		t.Fatalf("search=%v", got)
	}
	if got := filterServices(list, "running", "mysql"); len(got) != 0 {
		t.Fatalf("combined=%v", got)
	}
	if got := filterServices(list, "all", "systemd/system"); len(got) != 3 {
		t.Fatalf("address search=%v", got)
	}
	if got := filterServices(list, "all", "nginx.service"); len(got) != 1 || got[0].Name != "nginx.service" {
		t.Fatalf("name search=%v", got)
	}

	byName := sortServices(list, ui.SortOrder{})
	if byName[0].Name != "mysql.service" || byName[2].Name != "redis.service" {
		t.Fatalf("sort name=%v", byName)
	}
	desc := sortServices(list, ui.SortOrder{Column: "服务名", Descending: true})
	if desc[0].Name != "redis.service" {
		t.Fatalf("sort desc=%v", desc)
	}
	byState := sortServices(list, ui.SortOrder{Column: "状态"})
	if byState[0].Name != "nginx.service" || byState[1].Name != "mysql.service" || byState[2].Name != "redis.service" {
		t.Fatalf("sort state=%v", byState)
	}
	byAddr := sortServices(list, ui.SortOrder{Column: "服务地址"})
	if byAddr[0].Name != "mysql.service" || byAddr[1].Name != "redis.service" || byAddr[2].Name != "nginx.service" {
		t.Fatalf("sort address=%v", byAddr)
	}
}

func TestServiceSummaryAndLabels(t *testing.T) {
	list := []serviceItem{
		{Name: "a", State: "running"},
		{Name: "b", State: "active"},
		{Name: "c", State: "failed"},
		{Name: "d", State: "stopped"},
		{Name: "e", State: "activating"},
		{Name: "f", State: ""},
	}
	sum := summarizeServices(list)
	if sum.total != 6 || sum.running != 2 || sum.failed != 1 || sum.stopped != 1 || sum.other != 2 {
		t.Fatalf("summary=%+v", sum)
	}
	if serviceStateLabel(serviceItem{State: "running"}) != "运行中" ||
		serviceStateLabel(serviceItem{State: "failed"}) != "失败" ||
		serviceStateLabel(serviceItem{State: "stopped"}) != "已停止" ||
		serviceStateLabel(serviceItem{State: ""}) != "未知" {
		t.Fatal("labels wrong")
	}
	title, msg := serviceActionConfirm(serviceItem{Name: "nginx.service"}, "stop")
	if title != "确认停止" || !strings.Contains(msg, "nginx.service") || !strings.Contains(msg, "中断") {
		t.Fatalf("confirm=%q %q", title, msg)
	}
	if serviceActionLabel("start") != "启动" || serviceActionLabel("stop") != "停止" || serviceActionLabel("restart") != "重启" {
		t.Fatal("action labels wrong")
	}
}

func TestServiceDialogStates(t *testing.T) {
	app := newTestApp(t)
	tab := newTerminalTab("svc", 1, "测试服务器", "", "/", nil)
	open := ui.NewSignal(true)
	show := ui.NewTester(func() {
		app.post = ui.Current().Post
		ui.Dialog(open, func(panel ui.Element) { serviceManageDialog(app, tab, panel) })
	}, 1280, 720)
	show.Frame()
	// 未连接会话：应呈现错误态并可重试
	for i := 0; i < 200; i++ {
		show.Frame()
		if show.HasExactText("获取服务列表失败") {
			break
		}
	}
	if !show.HasExactText("获取服务列表失败") || !show.HasExactText("重试") {
		t.Fatal(show.Texts())
	}
	// 工具栏状态筛选与搜索框始终可用
	for _, label := range []string{"全部", "运行中", "已停止", "失败"} {
		if !show.HasExactText(label) {
			t.Fatalf("missing chip %s: %v", label, show.Texts())
		}
	}
}
