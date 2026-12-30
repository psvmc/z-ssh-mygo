package appui

import (
	"github.com/egoist/mygo/ui"

	"strings"
	"testing"
)

func TestToolListViews(t *testing.T) {
	cmd := "worker --path=" + strings.Repeat("/folder", 25)
	addr := "2001:db8:1234:5678:abcd:ef12:3456:7890"
	for _, id := range []string{"ip-list", "shell-job-manage", "command-history"} {
		t.Run(id, func(t *testing.T) {
			loading, msg := ui.NewSignal(false), ui.NewSignal("")
			ran, action := "", ""
			button, want := "复制命令", cmd
			tt := ui.NewTester(func() {
				dialogWithClose(ui.NewSignal(true), func(panel ui.Element) {
					toolDialogShell(panel, toolByID(id).Title, func() {
						refresh := func() { msg.Set("") }
						switch id {
						case "ip-list":
							button, want = "复制地址", addr
							ipAddressView(ui.NewSignalFunc([]ipItem{{"eth0", addr, "inet6", "公网"}, {"docker0", "172.17.0.1", "inet", "Docker"}, {"eth1", "192.168.0.1", "inet", "内网"}}, nil), loading, msg, refresh)
						case "shell-job-manage":
							button = "复制"
							shellJobsView(ui.NewSignalFunc([]shellJob{{"suspended", 2, 12345, "Stopped", cmd}, {"background", 3, 2232, "Running", "sleep 30 &"}}, nil), loading, msg, ui.NewSignal(false), ui.NewSignal(true), refresh, func(a string, n int) {
								if n == 2 {
									action = a
								}
							})
						default:
							commandHistoryView(ui.NewSignalFunc([]commandHistoryItem{{Command: cmd, ExecutedAt: "2026-12-01T12:34:56Z"}, {Command: cmd}, {Command: "pwd"}}, nil), loading, msg, refresh, func(s string) { ran = s })
						}
					}, nil)
				})
			}, 900, 560)
			defer tt.Close()
			tt.Frame()
			if err := tt.Click(button); err != nil || tt.Clipboard() != want || ran != "" || action != "" {
				t.Fatalf("copy %s: %v %v", button, err, tt.Texts())
			}
			if id == "shell-job-manage" {
				if err := tt.Click("转后台"); err != nil || action != "bg" {
					t.Fatalf("action %v %v", action, err)
				}
			}
			if id == "command-history" {
				if err := tt.Click("重新执行"); err != nil || ran != cmd {
					t.Fatalf("run %v", err)
				}
			}
			msg.Set("读取失败")
			tt.Frame()
			if err := tt.Click("重试"); err != nil || msg.Peek() != "" {
				t.Fatal("retry failed", err)
			}
		})
	}
}

func TestServerGroupFormLayout(t *testing.T) {
	a := newTestApp(t)
	a.groupModel = newGroupFormModel()
	a.openGroupDialog(0)
	tt := ui.NewTester(func() { groupForm(a, a.groupModel) }, 900, 560)
	defer tt.Close()
	name, ok := tt.Find("分组名称")
	parent, found := tt.Find("父分组")
	if !ok || !found || name.X != parent.X || name.Y >= parent.Y || !tt.HasExactText("无（顶级分组）") {
		t.Fatal(tt.Texts())
	}
	if err := tt.Click("取消"); err != nil || a.GroupDialog.Peek() {
		t.Fatal("cancel group form", err)
	}
}
