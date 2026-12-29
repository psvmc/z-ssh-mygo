package terminal

import (
	"strings"
	"testing"
)

func TestParseDirUsageOutputSkipsParentWhenChildrenExist(t *testing.T) {
	out := "2048\t/var\n1024\t/var/log\n512\t/var/lib\n"
	items, totalKB := parseDirUsageOutput(out, "/var")
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d: %+v", len(items), items)
	}
	if totalKB != 2048 {
		t.Fatalf("expected total 2048, got %d", totalKB)
	}
	if items[0].Path != "/var/log" || items[0].SizeKB != 1024 {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
}

func TestParseDirUsageOutputKeepsSingleDirectory(t *testing.T) {
	out := "128\t/home/user\n"
	items, totalKB := parseDirUsageOutput(out, "/home/user")
	if len(items) != 0 {
		t.Fatalf("expected 0 direct children, got %d: %+v", len(items), items)
	}
	if totalKB != 128 {
		t.Fatalf("expected total 128, got %d", totalKB)
	}
}

func TestParseDirUsageOutputSpaceSeparated(t *testing.T) {
	out := "512 /tmp/cache\n256 /tmp/logs\n1024 /tmp\n"
	items, totalKB := parseDirUsageOutput(out, "/tmp")
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if totalKB != 1024 {
		t.Fatalf("expected total 1024, got %d", totalKB)
	}
}

func TestParseDirUsageLineWithKind(t *testing.T) {
	entry, ok := parseDirUsageLineWithKind("2048\t/data/logs\tfile")
	if !ok || entry.Kind != "file" || entry.SizeKB != 2048 {
		t.Fatalf("unexpected entry: ok=%v %+v", ok, entry)
	}
}

func TestParseDirUsageOutputWithKindDirectChildrenOnly(t *testing.T) {
	out := "4096\t/data\n2048\t/data/app\tfile\n1024\t/data/logs\tdir\n512\t/data/readme.txt\tfile\n"
	items, totalKB := parseDirUsageOutputWithKind(out, "/data")
	if len(items) != 3 {
		t.Fatalf("expected 3 direct children, got %d: %+v", len(items), items)
	}
	if totalKB != 4096 {
		t.Fatalf("expected total 4096, got %d", totalKB)
	}
	for _, item := range items {
		if strings.Count(strings.TrimPrefix(item.Path, "/data/"), "/") > 0 {
			t.Fatalf("nested path should not appear: %+v", item)
		}
	}
}

func TestParseDirUsageOutputFiltersNestedPaths(t *testing.T) {
	out := "1024\t/data/logs/2024\tdir\n2048\t/data/logs\tdir\n512\t/data/readme.txt\tfile\n4096\t/data\tdir\n"
	items, totalKB := parseDirUsageOutputWithKind(out, "/data")
	if len(items) != 2 {
		t.Fatalf("expected 2 direct children, got %d: %+v", len(items), items)
	}
	if totalKB != 4096 {
		t.Fatalf("expected total 4096, got %d", totalKB)
	}
	if items[0].Path != "/data/logs" || items[1].Path != "/data/readme.txt" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestIsDirectChildOf(t *testing.T) {
	cases := []struct {
		base, entry string
		want        bool
	}{
		{"/data", "/data/logs", true},
		{"/data", "/data/readme.txt", true},
		{"/data", "/data/logs/2024", false},
		{"/data", "/data", false},
		{"/data", "/other", false},
		{"/", "/var", true},
		{"/", "/var/log", false},
	}
	for _, c := range cases {
		if got := isDirectChildOf(c.base, c.entry); got != c.want {
			t.Fatalf("isDirectChildOf(%q, %q) = %v, want %v", c.base, c.entry, got, c.want)
		}
	}
}

func TestGetDirUsageUsesRemotePathClean(t *testing.T) {
	if got := normalizeRemotePath("/"); got != "/" {
		t.Fatalf("normalizeRemotePath('/') = %q, want /", got)
	}
	if got := normalizeRemotePath("/var/log/"); got != "/var/log" {
		t.Fatalf("normalizeRemotePath('/var/log/') = %q, want /var/log", got)
	}
}

func TestBuildDirUsageCommandRootOmitsOneFileSystem(t *testing.T) {
	cmd := buildDirUsageCommand("/", "'/'")
	if strings.Contains(cmd, " -x") || strings.Contains(cmd, "-xk") {
		t.Fatalf("root dir usage should not use du -x (mount points like /data): %s", cmd)
	}
	if !strings.Contains(cmd, "-path '/proc'") {
		t.Fatalf("root dir usage should skip pseudo fs via find prune: %s", cmd)
	}
	if strings.Contains(cmd, "head -n") {
		t.Fatalf("should not limit result count: %s", cmd)
	}
}

func TestBuildDirUsageCommandNonRoot(t *testing.T) {
	cmd := buildDirUsageCommand("/data", "'/data'")
	if strings.Contains(cmd, " -x") {
		t.Fatalf("should not use du -x: %s", cmd)
	}
	if !strings.Contains(cmd, "-type f") {
		t.Fatalf("should include direct files via find: %s", cmd)
	}
	if !strings.Contains(cmd, "--max-depth=0") && !strings.Contains(cmd, " -sk ") {
		t.Fatalf("should summarize each child only, not recurse: %s", cmd)
	}
	if strings.Contains(cmd, "head -n") {
		t.Fatalf("should not limit result count: %s", cmd)
	}
}
