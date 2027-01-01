package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDiskManageThreeTabs(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("t1", 1, "srv", "sid", "/", nil)
	tt := ui.NewTester(func() {
		a.post = ui.Current().Post
		dialogWithClose(ui.NewSignal(true), func(panel ui.Element) {
			diskManageDialog(a, tab, panel)
		})
	}, 1280, 800)
	defer tt.Close()
	tt.Frame()

	for _, want := range []string{"磁盘管理", "磁盘总览", "标准分区", "LVM 分区", "全部设备"} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q: %v", want, tt.Texts())
		}
	}
	if _, ok := tt.Find("刷新"); !ok {
		t.Fatal("overview refresh missing")
	}

	if err := tt.Click("标准分区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasExactText("磁盘 → 分区 → 文件系统") {
		t.Fatalf("standard partition heading missing: %v", tt.Texts())
	}

	if err := tt.Click("LVM 分区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasExactText("物理卷 → 卷组 → 逻辑卷 → 文件系统") {
		t.Fatalf("lvm heading missing: %v", tt.Texts())
	}

	if err := tt.Click("磁盘总览"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasExactText("全部设备") {
		t.Fatalf("overview content missing: %v", tt.Texts())
	}

	if list := toolMatches("收藏", "", []string{"disk-partition"}); len(list) != 1 || list[0].ID != "disk-manage" {
		t.Fatalf("old disk-partition favorite alias lost: %v", list)
	}
}
