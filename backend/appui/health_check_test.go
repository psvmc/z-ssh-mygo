package appui

import (
	"strings"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestHealthCheckContent(t *testing.T) {
	if spec := toolByID("health-check"); spec == nil || spec.Title != "主机体检" {
		t.Fatal("health-check tool spec missing")
	}
	if toolDetails["health-check"].symbol == nil || toolDetails["health-check"].summary == "" {
		t.Fatal("health-check drawer detail missing")
	}
	a := newTestApp(t)
	res := healthResult{
		Host: healthHost{
			Hostname: "srv-01", OS: "Ubuntu 24.04", Kernel: "6.8.0", Architecture: "x86_64",
			Uptime: "5 days", LoadAverage: "0.36 0.24 0.18", Timezone: "Asia/Shanghai", CPUCount: 4,
		},
		Items: []healthItem{
			{Group: "资源使用", Title: "CPU 使用率", Status: "ok", Value: "12.5%", Detail: "共 4 核 · 最高：java 3.1%"},
			{Group: "资源使用", Title: "Swap 使用", Status: "ok", Value: "9.8%", Detail: "已用 100 MB / 总计 1.0 GB"},
			{Group: "服务与进程", Title: "失败服务", Status: "warn", Value: "1 个", Detail: "nginx.service", Advice: "在服务管理中查看并重启失败的服务"},
			{Group: "服务与进程", Title: "僵尸进程", Status: "warn", Value: "1 个", Detail: "PID 4321（父 PID 1234，bash）", Advice: "终止或重启对应的父进程可回收僵尸进程"},
			{Group: "系统配置", Title: "防火墙状态", Status: "danger", Value: "未检测到启用的防火墙", Advice: "确认主机防火墙或云安全组策略"},
		},
		Zombies: []healthZombie{{
			PID: 4321, PPID: 1234, Name: "bash", ParentName: "node", ParentArgs: "node server.js",
			ParentUnit: "docker-0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.scope", ParentExe: "/usr/bin/java", ParentContainer: "java-app",
		}},
		Swap: &healthSwap{Enabled: true, TotalMB: 1024, UsedMB: 100, Percent: 9.8},
		OK:   2, Warn: 2, Danger: 1, CheckedAt: "2026-01-01 12:00:00",
	}
	result := ui.NewSignal(&res)
	loading := ui.NewSignal(false)
	failure := ui.NewSignal("")
	loadCalls := 0
	openedTool := ""
	tt := ui.NewTester(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
			healthCheckContent(a, "sid", result, loading, failure, func() { loadCalls++ }, func(id string) { openedTool = id })
		})
	}, 1000, 700)
	defer tt.Close()
	tt.Frame()

	for _, want := range []string{
		"srv-01", "最近检查：2026-01-01 12:00:00", "严重 1", "警告 2", "正常 2",
		"CPU 使用率", "12.5%", "失败服务", "nginx.service", "僵尸进程",
		"建议：在服务管理中查看并重启失败的服务", "防火墙状态", "未检测到启用的防火墙", "禁用",
		"服务管理", "处理",
	} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("复制报告"); err != nil {
		t.Fatal(err)
	}
	report := tt.Clipboard()
	if !strings.Contains(report, "主机体检报告") || !strings.Contains(report, "nginx.service") || !strings.Contains(report, "[严重]") {
		t.Fatalf("unexpected report: %q", report)
	}
	if err := tt.Click("重新检查"); err != nil || loadCalls != 1 {
		t.Fatalf("refresh not triggered: err=%v calls=%d", err, loadCalls)
	}

	if err := tt.Click("处理"); err != nil {
		t.Fatal("zombie handle button missing:", err, tt.Texts())
	}
	tt.Frame()
	for _, want := range []string{"僵尸进程处理", "PID 4321 · bash", "父进程：PID 1234 · node · node server.js", "来源：容器 java-app · docker-0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef.scope · /usr/bin/java", "通知回收", "结束父进程", "关闭"} {
		if !tt.HasExactText(want) {
			t.Fatalf("zombie dialog missing %q: %v", want, tt.Texts())
		}
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasExactText("僵尸进程处理") {
		t.Fatalf("zombie dialog should close: %v", tt.Texts())
	}

	if err := tt.Click("服务管理"); err != nil || openedTool != "service-list" {
		t.Fatalf("service action failed: err=%v tool=%q", err, openedTool)
	}
	if err := tt.Click("禁用"); err != nil {
		t.Fatal("swap action missing:", err)
	}
	tt.Frame()
	if !tt.HasExactText("关闭所有 Swap 后，若物理内存耗尽将直接触发 OOM，确定继续？") {
		t.Fatalf("swap disable confirmation missing: %v", tt.Texts())
	}
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()

	loading.Set(true)
	tt.Frame()
	if !tt.HasExactText("正在检查主机状态…") {
		t.Fatalf("loading state missing: %v", tt.Texts())
	}

	loading.Set(false)
	failure.Set("连接已变更，请重新打开主机体检")
	tt.Frame()
	if !tt.HasExactText("连接已变更，请重新打开主机体检") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("重试"); err != nil || loadCalls != 2 {
		t.Fatalf("retry not triggered: err=%v calls=%d", err, loadCalls)
	}
}

func TestHealthActionForItem(t *testing.T) {
	for _, tc := range []struct {
		item  healthItem
		label string
		tool  string
	}{
		{healthItem{Title: "CPU 使用率", Status: "danger"}, "查看进程", "process-manage"},
		{healthItem{Title: "系统负载", Status: "warn"}, "查看进程", "process-manage"},
		{healthItem{Title: "内存使用率", Status: "warn"}, "内存排查", "memory-diagnose"},
		{healthItem{Title: "磁盘空间", Status: "danger"}, "磁盘管理", "disk-manage"},
		{healthItem{Title: "失败服务", Status: "warn"}, "服务管理", "service-list"},
		{healthItem{Title: "时间同步", Status: "warn"}, "时间设置", "time-sync"},
		{healthItem{Title: "防火墙状态", Status: "warn"}, "防火墙", "firewall"},
		{healthItem{Title: "内存使用率", Status: "ok"}, "", ""},
		{healthItem{Title: "Swap 使用", Status: "warn"}, "", ""},
	} {
		label, tool := healthActionForItem(tc.item)
		if label != tc.label || tool != tc.tool {
			t.Fatalf("%s/%s: got %q %q want %q %q", tc.item.Title, tc.item.Status, label, tool, tc.label, tc.tool)
		}
	}
}
