package terminal

import (
	"os/exec"
	"strings"
	"testing"
)

func TestBuildDiskPartitionCommandCreatePartition(t *testing.T) {
	cmd, err := buildDiskPartitionCommand(DiskPartitionActionRequest{
		Action: "create_partition",
		Device: "/dev/sda",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cmd == "" || !strings.Contains(cmd, "parted") {
		t.Fatalf("unexpected cmd: %s", cmd)
	}
}

func TestBuildDiskPartitionCommandMkfs(t *testing.T) {
	cmd, err := buildDiskPartitionCommand(DiskPartitionActionRequest{
		Action: "mkfs",
		Device: "/dev/sda1",
		FSType: "xfs",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cmd, "mkfs.xfs") {
		t.Fatalf("unexpected cmd: %s", cmd)
	}
}

func TestBuildDiskPartitionCommandLVM(t *testing.T) {
	cmd, err := buildDiskPartitionCommand(DiskPartitionActionRequest{
		Action: "lvcreate",
		VGName: "data_vg",
		LVName: "data_lv",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cmd, "100%FREE") {
		t.Fatalf("unexpected cmd: %s", cmd)
	}
}

func TestBuildDiskPartitionCommandRejectInvalidDevice(t *testing.T) {
	_, err := buildDiskPartitionCommand(DiskPartitionActionRequest{
		Action: "mkfs",
		Device: "/etc/passwd",
	})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestBuildGrowPartitionCommand(t *testing.T) {
	cmd, err := buildDiskPartitionCommand(DiskPartitionActionRequest{
		Action:       "grow_partition",
		Device:       "/dev/sda2",
		ParentDevice: "/dev/sda",
		PartNumber:   "2",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cmd, "growpart") && !strings.Contains(cmd, "resizepart") {
		t.Fatalf("unexpected cmd: %s", cmd)
	}
}

func TestBuildSetupLVMCommand(t *testing.T) {
	cmd, err := buildDiskPartitionCommand(DiskPartitionActionRequest{
		Action: "setup_lvm",
		Device: "/dev/sda1",
		VGName: "data_vg",
		LVName: "data_lv",
		FSType: "ext4",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"pvcreate", "vgcreate", "lvcreate", "mkfs.ext4"} {
		if !strings.Contains(cmd, part) {
			t.Fatalf("missing %s in cmd: %s", part, cmd)
		}
	}
}

func TestPartitionHelpers(t *testing.T) {
	if got := parentDiskFromPartName("sda2"); got != "/dev/sda" {
		t.Fatalf("parent disk: %s", got)
	}
	if got := partitionNumber("nvme0n1p3"); got != "3" {
		t.Fatalf("part number: %s", got)
	}
}

func TestDiskTreeExistingFilesystems(t *testing.T) {
	disk := buildDiskPartitionNode(lsblkNode{Name: "vdb", Type: "disk", Fstype: "ext4", Mountpoint: "/data"}, lvmHierarchy{}, nil)
	if !disk.Mounted || disk.FSType != "ext4" || len(disk.Children) != 1 || disk.Children[0].Kind != "filesystem" {
		t.Fatalf("whole disk: %+v", disk)
	}
	lv := lvInfo{path: "/dev/data-vg/web", vgName: "data-vg", lvName: "web", size: "10g"}
	h := lvmHierarchy{pvs: map[string]pvInfo{"/dev/vdc": {vgName: "data-vg"}}, lvs: map[string]lvInfo{lv.path: lv}, lvsByVG: map[string][]lvInfo{"data-vg": {lv}}}
	d := lsblkNode{Name: "vdc", Type: "disk", Fstype: "LVM2_member", Children: []lsblkNode{{Type: "lvm", Name: "data--vg-web", Kname: "dm-0", Fstype: "xfs"}}}
	mounts := map[string]mountEntry{}
	indexLVFilesystems([]lsblkNode{d}, h, mounts)
	tree := buildDiskPartitionNode(d, h, mounts)
	if len(tree.Children) != 1 || tree.Children[0].VGName != "data-vg" {
		t.Fatalf("wrong PV: %+v", tree)
	}
	got := tree.Children[0].Children[0].Children[0]
	if got.FSType != "xfs" || got.Mounted || got.Path != lv.path {
		t.Fatalf("unmounted LV: %+v", got)
	}
}

func TestDiskActionSafetyAndSetup(t *testing.T) {
	req := DiskPartitionActionRequest{Action: "setup_lvm", Device: "/dev/vdb1", VGName: "data", LVName: "web", FSType: "ext4", MountPoint: "/srv/data"}
	cmd, err := buildDiskPartitionCommand(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"lsblk -nr", "blkid -p", "pvcreate", "lvcreate", "mkfs.ext4", "/srv/data", "mount '/dev/data/web'"} {
		if !strings.Contains(cmd, s) {
			t.Fatalf("missing %s in %s", s, cmd)
		}
	}
	req.MountPoint = "/"
	if req.Validate() == nil {
		t.Fatal("root mount accepted")
	}
	req = DiskPartitionActionRequest{Action: "grow_all", ParentDevice: "/dev/vda", PartNumber: "1", Device: "/dev/vda1", FSType: "ext4"}
	cmd, err = buildDiskPartitionCommand(req)
	if err != nil || !strings.Contains(cmd, "fi || exit 1") || !strings.Contains(cmd, "resize2fs") {
		t.Fatalf("%v %s", err, cmd)
	}
}

func TestDiskActionShellSyntax(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh unavailable")
	}
	for _, action := range []string{"create_partition", "grow_partition", "grow_filesystem", "grow_all", "mkfs", "mount", "pvcreate", "pvresize", "vgcreate", "vgextend", "lvcreate", "lvextend", "grow_lvm", "setup_lvm"} {
		t.Run(action, func(t *testing.T) {
			req := DiskPartitionActionRequest{Action: action, Device: "/dev/vdb1", ParentDevice: "/dev/vdb", PartNumber: "1", VGName: "data", LVName: "web", FSType: "ext4", MountPoint: "/srv/web"}
			script, err := buildDiskPartitionCommand(req)
			if err != nil {
				t.Fatal(err)
			}
			// 只解析语法，不执行任何磁盘命令。
			check := exec.Command(sh, "-n")
			check.Stdin = strings.NewReader(script)
			if out, err := check.CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}
		})
	}
}

func TestMountedUsage(t *testing.T) {
	nodes := []DiskPartitionNode{{Kind: "disk", Children: []DiskPartitionNode{{Kind: "lv", Mounted: true, MountPoint: "/srv data"}, {Kind: "lv"}}}}
	attachDiskUsage(nodes, []DiskStats{{MountedOn: "/srv data", SizeMB: 120, UsedMB: 80, AvailMB: 40, UsagePercent: 67}})
	if nodes[0].Usage != nil || nodes[0].Children[1].Usage != nil || nodes[0].Children[0].Usage == nil || nodes[0].Children[0].Usage.UsedMB != 80 {
		t.Fatal(nodes)
	}
}
