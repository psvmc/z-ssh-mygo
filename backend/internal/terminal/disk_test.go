package terminal

import (
	"strings"
	"testing"
)

func TestFormatLsblkSize(t *testing.T) {
	if got := formatLsblkSize("500G"); got != "500G" {
		t.Fatalf("string size = %q", got)
	}
	if got := formatLsblkSize(float64(1073741824)); got != "1.0GiB" {
		t.Fatalf("byte size = %q", got)
	}
}

func TestParseFindmntOutput(t *testing.T) {
	out := "/dev/sda1 / ext4 rw,relatime\n/dev/mapper/vg-lv /data xfs rw,noatime\n"
	m := parseFindmntOutput(out)
	if m["/dev/sda1"].target != "/" || m["/dev/sda1"].options != "rw,relatime" {
		t.Fatalf("unexpected map: %+v", m["/dev/sda1"])
	}
}

func TestResolveMountFrom(t *testing.T) {
	fstab := map[string]bool{"/dev/sda1": true, "/": true}
	info := DiskInfo{Mounted: true, MountPoint: "/", MountOpts: "rw"}
	if got := resolveMountFrom(info, "/dev/sda1", "/", fstab); got != "fstab" {
		t.Fatalf("want fstab, got %q", got)
	}
	if got := resolveMountFrom(DiskInfo{Mounted: true, MountPoint: "/mnt"}, "/dev/sdb1", "/mnt", map[string]bool{}); got != "临时挂载" {
		t.Fatalf("want temp mount, got %q", got)
	}
}

func TestIsLikelyLsblkJSON(t *testing.T) {
	raw := "WARNING: old snapshot\n{\"blockdevices\":[{\"name\":\"sda\"}]}\n"
	if !isLikelyLsblkJSON(raw) {
		t.Fatal("expected valid lsblk json with prefix noise")
	}
	jsonStr := extractJSONObject(raw)
	if jsonStr == "" || !strings.Contains(jsonStr, "sda") {
		t.Fatalf("extract json failed: %q", jsonStr)
	}
}

func TestParseLsblkPlain(t *testing.T) {
	out := `NAME="sda" KNAME="sda" TYPE="disk" SIZE="500G" MOUNTPOINT="" FSTYPE="" PKNAME=""`
	nodes := parseLsblkPlain(out)
	if len(nodes) != 1 || nodes[0].Name != "sda" || nodes[0].Type != "disk" {
		t.Fatalf("unexpected plain parse: %+v", nodes)
	}
}

func TestParseLsblkJSON(t *testing.T) {
	raw := "note\n{\"blockdevices\":[{\"name\":\"sda\",\"type\":\"disk\",\"size\":\"500G\"}]}"
	nodes, err := parseLsblkJSON(raw)
	if err != nil || len(nodes) != 1 || nodes[0].Name != "sda" {
		t.Fatalf("parseLsblkJSON failed: %+v err=%v", nodes, err)
	}
}

func TestParseDiskAuxOutput(t *testing.T) {
	out := `__MNT__
/dev/sda1 / ext4 rw
__FSTAB__
/dev/sda1	/
__LVS__
/dev/mapper/vg-lv|vg|lv`
	data := parseDiskAuxOutput(out)
	if !strings.Contains(data.mount, "/dev/sda1") || !strings.Contains(data.fstab, "/dev/sda1") {
		t.Fatalf("unexpected aux parse: %+v", data)
	}
	if !strings.Contains(data.lvm, "vg|lv") {
		t.Fatalf("unexpected lvm section: %q", data.lvm)
	}
}

func TestParseLsblkAny(t *testing.T) {
	jsonOut := `{"blockdevices":[{"name":"sda","type":"disk","size":"500G"}]}`
	nodes, err := parseLsblkAny(jsonOut)
	if err != nil || len(nodes) != 1 {
		t.Fatalf("parseLsblkAny json failed: %+v err=%v", nodes, err)
	}
	plainOut := `NAME="sdb" TYPE="disk" SIZE="1T"`
	nodes, err = parseLsblkAny(plainOut)
	if err != nil || len(nodes) != 1 || nodes[0].Name != "sdb" {
		t.Fatalf("parseLsblkAny plain failed: %+v err=%v", nodes, err)
	}
}

func TestParseLsblkAnyReparentByPKName(t *testing.T) {
	out := `NAME="sda" KNAME="sda" TYPE="disk" SIZE="500G" MOUNTPOINT="" FSTYPE="" PKNAME=""
NAME="sda1" KNAME="sda1" TYPE="part" SIZE="100G" MOUNTPOINT="" FSTYPE="ext4" PKNAME="sda"
NAME="sda2" KNAME="sda2" TYPE="part" SIZE="400G" MOUNTPOINT="/data" FSTYPE="xfs" PKNAME="sda"`
	nodes, err := parseLsblkAny(out)
	if err != nil {
		t.Fatalf("parseLsblkAny error: %v", err)
	}
	if len(nodes) != 1 || nodes[0].Name != "sda" {
		t.Fatalf("expected single root sda, got %+v", nodes)
	}
	if len(nodes[0].Children) != 2 {
		t.Fatalf("expected sda to have 2 partition children, got %d: %+v", len(nodes[0].Children), nodes[0].Children)
	}
	for _, c := range nodes[0].Children {
		if c.Type != "part" {
			t.Fatalf("expected part type child, got %q", c.Type)
		}
	}
}

func TestParseLsblkAnyReparentWithoutPKName(t *testing.T) {
	// 模拟 lsblk -l 简短输出，PKNAME 缺失，需要按命名约定推断父盘
	out := `nvme0n1 disk 500G
nvme0n1p1 part 100G
nvme0n1p2 part 400G`
	nodes, err := parseLsblkAny(out)
	if err != nil {
		t.Fatalf("parseLsblkAny error: %v", err)
	}
	if len(nodes) != 1 || nodes[0].Name != "nvme0n1" {
		t.Fatalf("expected single root nvme0n1, got %+v", nodes)
	}
	if len(nodes[0].Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(nodes[0].Children))
	}
}

func TestParentNameFromChildName(t *testing.T) {
	cases := map[string]string{
		"sda1":      "sda",
		"sdb12":     "sdb",
		"nvme0n1p3": "nvme0n1",
		"sda":       "",
		"":          "",
	}
	for in, want := range cases {
		if got := parentNameFromChildName(in); got != want {
			t.Fatalf("parentNameFromChildName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestRemoteShell(t *testing.T) {
	got := remoteShell(`lsblk -J`)
	if !strings.Contains(got, "sh -c") || !strings.Contains(got, "lsblk") {
		t.Fatalf("unexpected shell wrap: %q", got)
	}
}

func TestLoginShell(t *testing.T) {
	got := loginShell(`lsblk -J`)
	if !strings.Contains(got, "bash -lc") || !strings.Contains(got, "lsblk") {
		t.Fatalf("unexpected login shell wrap: %q", got)
	}
}

func TestDiskViewMapperAlias(t *testing.T) {
	node := lsblkNode{Name: "vg--prod-lv--data", Path: "/dev/dm-0", Type: "lvm"}
	info := diskInfoFromLsblk(node, "sda", nil, nil, nil)
	if info.VGName != "vg-prod" || info.LVName != "lv-data" {
		t.Fatalf("unexpected mapper alias: %+v", info)
	}
}

func TestDiskInfoFromLsblkLVM(t *testing.T) {
	node := lsblkNode{
		Name:       "vg-lv",
		Path:       "/dev/mapper/vg-lv",
		Type:       "lvm",
		Size:       "100G",
		Mountpoint: "/data",
		Fstype:     "xfs",
	}
	lvmMap := map[string]lvmEntry{
		"/dev/mapper/vg-lv": {vgName: "vg", lvName: "lv"},
	}
	info := diskInfoFromLsblk(node, "sda", map[string]mountEntry{}, map[string]bool{}, lvmMap)
	if !info.IsLVM || info.VGName != "vg" || info.LVName != "lv" || !info.Mounted {
		t.Fatalf("unexpected lvm info: %+v", info)
	}
}
