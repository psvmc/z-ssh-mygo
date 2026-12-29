package terminal

import (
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
