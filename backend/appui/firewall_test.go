package appui

import (
	"github.com/egoist/mygo/ui"
	"testing"
)

func TestFirewallView(t *testing.T) {
	table, chain, q := ui.NewSignal("filter"), ui.NewSignal("all"), ui.NewSignal("")
	open := ui.NewSignal(false)
	rules := []firewallRule{
		{Num: 1, Chain: "INPUT", Target: "ACCEPT", Protocol: "tcp", Source: "192.168.100.0/24", Destination: "0.0.0.0/0", Port: "443"},
		{Num: 2, Chain: "INPUT", Target: "DROP", Protocol: "all", Source: "0.0.0.0/0", Destination: "0.0.0.0/0"},
		{Num: 1, Chain: "OUTPUT", Target: "RETURN", Protocol: "udp", Source: "0.0.0.0/0", Destination: "10.0.1.2", Port: "53"},
	}
	tt := ui.NewTester(func() {
		dialogWithClose(ui.NewSignal(true), func(panel ui.Element) {
			toolDialogShell(panel, toolByID("firewall").Title, func() {
				firewallToolbar(table, chain, q, func() {}, func() { open.Set(true) })
				ui.Dynamic(func() { firewallList(rules, chain.Get(), q.Get(), func(firewallRule) {}) })
				firewallForm(open, table, func(map[string]any) { t.Error("unexpected submission") })
			}, nil)
		})
	}, 900, 560)
	defer tt.Close()
	check := func(want ...string) {
		t.Helper()
		tt.Frame()
		for _, v := range want {
			if !tt.HasExactText(v) {
				t.Fatalf("missing %s in %v", v, tt.Texts())
			}
		}
	}
	check("显示 3 / 3 条", "允许 1", "丢弃或拒绝 1", "其他 1")
	if err := tt.Click("添加规则"); err != nil {
		t.Fatal(err)
	}
	check("添加规则", "取消")
	if err := tt.Click("取消"); err != nil {
		t.Fatal(err)
	}
	chain.Set("INPUT")
	check("显示 2 / 3 条", "其他 0")
	q.Set(" TCP ")
	check("显示 1 / 3 条", "允许 1", "丢弃或拒绝 0")
	q.Set("53")
	check("没有匹配的规则，请调整筛选条件")
}

func TestFormFooterPosition(t *testing.T) {
	for _, count := range []int{1, 40} {
		tt := ui.NewTester(func() {
			dialogFrame(ui.NewSignal(true), "添加规则", pxW(560), 80, func() {
				for i := 0; i < count; i++ {
					ui.Text("表单内容")
				}
			}, func() {
				dlgDefaultButton("取消", func() {})
				dlgPrimaryButton("添加", func() {})
			})
		}, 900, 560)
		cancel, ok := tt.Find("取消")
		add, found := tt.Find("添加")
		title, visible := tt.Find("添加规则")
		// 标题和底栏按钮的中心应关于窗口中线对称。
		delta := title.Y + title.H/2 + add.Y + add.H/2 - 560
		if !visible || !ok || !found || cancel.Y != add.Y || cancel.X >= add.X || delta < -2 || delta > 2 || add.Y+add.H > 560 {
			t.Errorf("rows=%d cancel=%+v add=%+v", count, cancel, add)
		}
		tt.Close()
	}
}
