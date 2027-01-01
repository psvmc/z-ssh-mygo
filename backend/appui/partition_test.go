package appui

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDiskActionAvailability(t *testing.T) {
	for _, v := range []struct {
		node partitionNode
		want []string
	}{
		{partitionNode{Kind: "disk"}, []string{"create_partition"}},
		{partitionNode{Kind: "disk", FSType: "ext4", MountPoint: "/"}, []string{"grow_filesystem"}},
		{partitionNode{Kind: "partition", FSType: "xfs"}, []string{"mount"}},
		{partitionNode{Kind: "partition", FSType: "swap"}, nil},
		{partitionNode{Kind: "partition", FSType: "ext4", Parent: "/dev/vda", PartNumber: "1", Mounted: true}, []string{"grow_partition", "grow_all", "grow_filesystem"}},
		{partitionNode{Kind: "partition"}, []string{"mkfs", "pvcreate", "setup_lvm"}},
		{partitionNode{Kind: "pv", VGName: "prod"}, []string{"pvresize"}},
		{partitionNode{Kind: "vg"}, []string{"lvcreate", "vgextend"}},
		{partitionNode{Kind: "lv", FSType: "xfs", Mounted: true}, []string{"lvextend", "grow_lvm", "grow_filesystem"}},
	} {
		if got := partitionActions(v.node, true); !slices.Equal(got, v.want) {
			t.Errorf("%v: %v want %v", v.node, got, v.want)
		}
	}
}

func TestDiskPartitionActions(t *testing.T) {
	for _, tc := range []struct {
		node partitionNode
		key  string
	}{
		{partitionNode{Kind: "disk", Name: "vdb", Path: "/dev/vdb", Size: "100G"}, "create_partition"},
		{partitionNode{Kind: "lv", Name: "data", Path: "/dev/vg/data", FSType: "ext4", MountPoint: "/srv"}, "grow_lvm"},
		{partitionNode{Kind: "partition", Name: "vdb1", Path: "/dev/vdb1"}, "mkfs"},
	} {
		t.Run(tc.key, func(t *testing.T) {
			action := ui.NewSignal("")
			var sent []partitionRequest
			tt := ui.NewTester(func() {
				dialogWithClose(ui.NewSignal(true), func(panel ui.Element) {
					toolDialogShell(panel, "磁盘分区", func() {
						partitionTable([]partitionNode{tc.node}, true, func(n partitionNode, k string) { action.Set(k) })
						dialogForWithClose(action, func(k string, p ui.Element) {
							partitionForm(p, tc.node, k, func() { action.Set("") }, func(req partitionRequest) { sent = append(sent, req) })
						})
					}, nil)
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
			click("操作")
			click(partitionLabels[tc.key])
			click("下一步")
			click("返回修改")
			if len(sent) != 0 {
				t.Fatal("submitted before confirmation")
			}
			click("下一步")
			click("确认执行")
			if len(sent) != 1 || sent[0].Action != tc.key || sent[0].Device != tc.node.Path {
				t.Fatal(sent)
			}
			if tc.key == "grow_lvm" && sent[0].End != "100%FREE" {
				t.Fatal(sent)
			}
		})
	}
}

func TestPartitionMenuDismiss(t *testing.T) {
	n := partitionNode{Name: "vdb1", Path: "/dev/vdb1", Kind: "partition", Parent: "vdb", PartNumber: "1", Size: "40G"}
	chosen := ""
	tt := ui.NewTester(func() {
		dialogWithClose(ui.NewSignal(true), func(panel ui.Element) {
			dialogFrameSwitchTool(panel, "磁盘管理", ui.NewSignal(1), []string{"磁盘总览", "标准分区", "LVM 分区"}, func() {
				partitionTable([]partitionNode{n, {Name: "vdc", Path: "/dev/vdc", Kind: "disk", Size: "80G"}}, true, func(node partitionNode, k string) { chosen = node.Path + " " + k })
			}, nil)
		})
	}, 900, 560)
	defer tt.Close()
	if err := tt.Click("操作"); err != nil {
		t.Fatal(err, tt.Texts())
	}
	tt.Frame()
	if col, ok := tt.Find("挂载点"); !ok || col.W < 20 {
		t.Fatal("mount column", col)
	}
	if !tt.HasExactText("扩容分区") || !tt.HasExactText("一键创建 LVM") {
		t.Fatal(tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasExactText("创建物理卷") || chosen != "" {
		t.Fatal(chosen, tt.Texts())
	}
	if err := tt.Click("操作"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("扩容分区"); err != nil || chosen != "/dev/vdb1 grow_partition" {
		t.Fatal(err, chosen)
	}
	tt.Frame()
	r, ok := tt.Find("/dev/vdc")
	if !ok {
		t.Fatal(tt.Texts())
	}

	point := ui.Point{X: r.X + 5, Y: r.Y + r.H/2}
	tt.ClickCount(point, 1)
	tt.ClickCount(point, 2)
	tt.Frame()
	if chosen != "/dev/vdc details" {
		t.Fatal("double click", chosen)
	}
}
