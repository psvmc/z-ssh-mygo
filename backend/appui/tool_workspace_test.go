package appui

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestHostDialogSizes(t *testing.T) {
	for _, id := range []string{"time-sync", "system-info"} {
		for _, width := range []float32{900, 1440} {
			height := float32(560)
			if width > 900 {
				height = 900
			}
			limit := float32(620)
			if id == "time-sync" {
				limit = 720
			}
			tt := ui.NewTester(func() {
				dialogWithClose(ui.NewSignal(true), func(panel ui.Element) {
					panel.Label("主机工具窗口")
					hostDialog(panel, id, limit, ui.NewSignal(false), func() {}, func() {
						if id == "system-info" {
							systemSummary(sysInfo{Hostname: "app-server-01", OS: "Ubuntu 24.04", Kernel: "6.8.0-51-generic", Arch: "x86_64", CPUCount: 8, MemoryTotal: "16 GB", Load: "0.36 0.24 0.18", Uptime: "5 days", Timezone: "Asia/Shanghai"})
							return
						}
						timeSettings(timeSyncInfo{LocalTime: "2026-12-30 21:18:02", UTCTime: "2026-12-30 13:18:02", RTC: "no", NTPEnabled: "yes", NTPSynced: "yes", NTPService: "chronyd", Timezone: "Asia/Shanghai", NTPServers: strings.Repeat("ntp.test ", 18)}, ui.NewSignal("Asia/Shanghai"), ui.NewSignal("pool.ntp.org"), func(string, map[string]any, string) {})
					})
				})
			}, width, height)
			tt.Frame()

			box, ok := tt.Find("主机工具窗口")
			if !ok || box.W > limit+1 || box.H > height*.93 {
				t.Fatal(id, box)
			}
			if id == "time-sync" {
				for _, label := range []string{"保存时区", "立即校时", "一键部署 / 启用", "启用", "停用"} {
					r, found := tt.Find(label)
					if !found || r.X+r.W > box.X+box.W || r.Y+r.H > box.Y+box.H {
						t.Error(label, r, box)
					}
				}
			}
			tt.Close()
		}
	}
}
func TestOutputDialogSizes(t *testing.T) {
	for _, out := range []string{"Total reclaimed space: 1.5GB", strings.Repeat("deleted: example\n", 100)} {
		open := ui.NewSignal(true)
		tt := ui.NewTester(func() { outputDialog(open, "清理结果", "镜像清理完成", out, 680, 540) }, 900, 560)
		tt.Frame()

		if b, ok := tt.Find("复制结果"); !ok || b.Y+b.H > 560 {
			t.Error(tt.Texts())
		}
		if err := tt.Click("关闭"); err != nil || open.Peek() {
			t.Fatal(err)
		}
		tt.Close()
	}
}
func TestToolWorkspaceBounds(t *testing.T) {
	for _, id := range []string{"ip-list", "command-history", "monitor", "disk-partition", "network-diag", "cross-server-migrate", "process-manage", "user-manage", "firewall", "crontab", "port-query", "shell-job-manage", "nginx-manage", "file-migrate", "disk-manage"} {
		tt := ui.NewTester(func() {
			dialogWithClose(ui.NewSignal(true), func(panel ui.Element) {
				panel.Label("面板")
				toolDialogShell(panel, toolByID(id).Title, func() {}, nil)
			})
		}, 1920, 1080)
		if r, ok := tt.Find("面板"); !ok || r.W > 1360 || r.H > 840 || r.H < 400 || id == "ip-list" && r.W > 760 {
			t.Error(id, r)
		}
		tt.Close()
	}
}

func TestCompactToolTabs(t *testing.T) {
	sel := ui.NewSignal(0)
	tt := ui.NewTester(func() {
		dialogWithClose(ui.NewSignal(true), func(panel ui.Element) {
			dialogFrameSwitchTool(panel, "网络诊断", sel, []string{"Ping", "DNS 解析", "HTTP 探测", "路由表"}, func() {}, nil)
		})
	}, 640, 480)
	defer tt.Close()
	tt.Frame()
	for _, label := range []string{"Ping", "HTTP 探测"} {
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s %v %v", label, err, tt.Texts())
		}
		tt.Frame()
	}
	if sel.Peek() != 2 {
		t.Fatal("tab selection", sel.Peek())
	}
}

func TestWorkspaceSearchClear(t *testing.T) {
	value := ui.NewSignal("filter")
	tt := ui.NewTester(func() { dlgSearchInput(value, "搜索", 240) }, 360, 80)
	defer tt.Close()
	if err := tt.Click("清空搜索"); err != nil || value.Peek() != "" {
		t.Fatal(err, value.Peek())
	}
}

func TestWorkspaceHeightLimits(t *testing.T) {
	if statsHeight(0) != 340 || statsHeight(6) <= statsHeight(1) || statsHeight(500) > 700 {
		t.Fatal("service count sizing")
	}
	if textDialogHeight("one line", 144, 460) >= textDialogHeight(strings.Repeat("output\n", 100), 144, 460) {
		t.Fatal("output sizing")
	}
}
