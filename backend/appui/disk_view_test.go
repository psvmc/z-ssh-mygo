package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

func TestDiskViewReadOnly(t *testing.T) {
	spec := toolByID("disk-manage")
	if spec.Title != "磁盘查看" || len(spec.Actions) != 0 || toolByID("disk-partition").Title != "磁盘分区" {
		t.Fatal("unexpected disk tools")
	}
	lv := partitionNode{Kind: "lv", Name: "data", Path: "/dev/prod/data", VGName: "prod", LVName: "data", Size: "80G", FSType: "xfs", Mounted: true, MountPoint: "/srv"}
	lv.Usage = &terminal.DiskStats{SizeMB: 81920, UsedMB: 40960, AvailMB: 40960, UsagePercent: 50}
	lv.Children = []partitionNode{{Kind: "filesystem", Name: "xfs", FSType: "xfs", Path: lv.Path, MountPoint: "/srv", Mounted: true, Usage: lv.Usage}}
	vg := partitionNode{Kind: "vg", Name: "prod", Path: "/dev/prod", VGName: "prod", Size: "90G", PVCount: 1, LVCount: 1, Children: []partitionNode{lv}}
	pv := partitionNode{Kind: "pv", Name: "vda1", Path: "/dev/vda1", VGName: "prod", Size: "90G", Children: []partitionNode{vg}}
	part := partitionNode{Kind: "partition", Name: "vda1", Path: "/dev/vda1", Size: "90G", FSType: "LVM2_member", Children: []partitionNode{pv}}
	disks := []partitionNode{{Name: "vda", Kind: "disk", Path: "/dev/vda", Size: "100G", Children: []partitionNode{part}}, {Name: "vdb", Kind: "disk", Path: "/dev/vdb", Size: "10G"}}
	if r := diskRows(disks, "", "/srv", nil); len(r) != 6 || r[4].depth != 4 || r[0].node.Name != "vda" {
		t.Fatal(r)
	}
	items := ui.NewSignalFunc(disks, nil)
	tt := ui.NewTester(func() {
		dialogWithClose(ui.NewSignal(true), func(p ui.Element) {
			toolDialogShell(p, spec.Title, func() { diskViewContent(items, ui.NewSignal(false), ui.NewSignal(""), func() {}) }, nil)
		})
	}, 900, 560)
	defer tt.Close()
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(label, err, tt.Texts())
		}
		tt.Frame()
	}
	if !tt.HasExactText("prod/data") || !tt.HasExactText("1 PV · 1 LV") || !tt.HasExactText("50%") {
		t.Fatal(tt.Texts())
	}
	click("全部折叠")
	if tt.HasExactText("prod/data") {
		t.Fatal(tt.Texts())
	}
	click("全部展开")
	click("折叠vda")
	if tt.HasExactText("prod/data") {
		t.Fatal(tt.Texts())
	}
	click("展开vda")
	click("全部设备")
	click("已挂载")
	if tt.HasExactText("vdb") || !tt.HasExactText("prod/data") || !tt.HasExactText("vda") {
		t.Fatal(tt.Texts())
	}
	click("复制路径")
	if tt.Clipboard() != "/dev/vda" {
		t.Fatal(tt.Clipboard(), tt.Texts())
	}
	click("详情")
	if tt.HasExactText("复制挂载点") {
		t.Fatal("unmounted disk")
	}
}
