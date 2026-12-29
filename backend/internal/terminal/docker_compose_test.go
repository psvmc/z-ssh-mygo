package terminal

import (
	"os/exec"
	"strings"
	"testing"
)

func TestIsComposeFileName(t *testing.T) {
	tests := []struct {
		name string
		want bool
	}{
		{"docker-compose.yml", true},
		{"compose.yml", true},
		{"docker-compose.preprod.with-qg-workers.yml", true},
		{"my-compose-app.yml", true},
		{"Compose.yml", true},
		{"docker-compose.yaml", true},
		{"compose.yaml", true},
		{"docker-compose.prod.yaml", true},
		{"compose.txt", false},
		{"compose.yml.bak", false},
		{"app.yml", false},
	}
	for _, tt := range tests {
		if got := isComposeFileName(tt.name); got != tt.want {
			t.Errorf("isComposeFileName(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestComposeStatusFromCounts(t *testing.T) {
	tests := []struct {
		total, running int
		want           string
	}{
		{0, 0, "down"},
		{2, 0, "stopped"},
		{2, 2, "up"},
		{3, 1, "partial"},
	}
	for _, tt := range tests {
		if got := composeStatusFromCounts(tt.total, tt.running); got != tt.want {
			t.Fatalf("composeStatusFromCounts(%d, %d) = %q, want %q", tt.total, tt.running, got, tt.want)
		}
	}
}

func TestParseComposeSearchLine(t *testing.T) {
	entry, ok := parseComposeSearchLine("/data/app/docker-compose.yml\t3\t2")
	if !ok {
		t.Fatal("expected ok")
	}
	if entry.Path != "/data/app/docker-compose.yml" {
		t.Fatalf("path = %q", entry.Path)
	}
	if entry.Dir != "/data/app" || entry.Name != "docker-compose.yml" {
		t.Fatalf("dir/name = %q / %q", entry.Dir, entry.Name)
	}
	if entry.Total != 3 || entry.Running != 2 || entry.Status != "partial" {
		t.Fatalf("counts/status = %d/%d/%q", entry.Total, entry.Running, entry.Status)
	}

	if _, ok := parseComposeSearchLine("bad-line"); ok {
		t.Fatal("expected invalid line to fail")
	}
}

func TestParseComposeSearchOutputSortsAndDedupes(t *testing.T) {
	out := "/b/compose.yml\t1\t1\n/a/docker-compose.yml\t0\t0\n/b/compose.yml\t1\t1\n"
	files := parseComposeSearchOutput(out)
	if len(files) != 2 {
		t.Fatalf("len = %d", len(files))
	}
	if files[0].Path != "/a/docker-compose.yml" || files[1].Path != "/b/compose.yml" {
		t.Fatalf("order = %q, %q", files[0].Path, files[1].Path)
	}
}

func TestBuildComposeSearchCommandIncludesParallelStatus(t *testing.T) {
	cmd := buildComposeSearchCommand("/data/tools/docker-compose-root")
	for _, part := range []string{
		"docker-compose-root",
		"docker ps -a",
		"com.docker.compose.project.config_files",
		"compose*.yml",
		"compose*.yaml",
		"timeout 90",
	} {
		if !strings.Contains(cmd, part) {
			t.Fatalf("command missing %q: %s", part, cmd)
		}
	}
}

func TestParseComposeSearchResultAggregatesByConfigFiles(t *testing.T) {
	out := strings.Join([]string{
		"__ZLINK_ROOT__\t/data/root",
		"__ZLINK_FILE__\t/data/root/a/docker-compose.yml",
		"__ZLINK_FILE__\t/data/root/b/compose.yaml",
		"__ZLINK_PS__\t/data/root/a/docker-compose.yml\t/data/root/a\trunning",
		"__ZLINK_PS__\t/data/root/a/docker-compose.yml\t/data/root/a\texited",
	}, "\n")
	parsed, err := parseComposeSearchResult(out)
	if err != nil {
		t.Fatalf("parse error: %v", err)
	}
	if parsed.resolvedRoot != "/data/root" {
		t.Fatalf("resolvedRoot = %q", parsed.resolvedRoot)
	}
	if len(parsed.files) != 2 {
		t.Fatalf("len(files) = %d", len(parsed.files))
	}
	if parsed.files[0].Path == "/data/root/a/docker-compose.yml" {
		f := parsed.files[0]
		if f.Total != 2 || f.Running != 1 || f.Status != "partial" {
			t.Fatalf("a counts = %d/%d/%q", f.Total, f.Running, f.Status)
		}
	} else {
		t.Fatalf("unexpected order: %q", parsed.files[0].Path)
	}
}

func TestParseComposeSearchResultRootErrors(t *testing.T) {
	if _, err := parseComposeSearchResult("__ZLINK_ERR__\tno_root\n"); err == nil {
		t.Fatal("expected error for missing root")
	}
	if _, err := parseComposeSearchResult("__ZLINK_ERR__\tno_docker\n"); err == nil {
		t.Fatal("expected error for missing docker")
	}
	if _, err := parseComposeSearchResult(""); err == nil {
		t.Fatal("expected error for empty output")
	}
}

func TestComposeStatusPerFileShellPOSIXSyntax(t *testing.T) {
	shell, err := exec.LookPath("dash")
	if err != nil {
		shell, err = exec.LookPath("sh")
		if err != nil {
			t.Skip("no POSIX shell available")
		}
	}
	out, err := exec.Command(shell, "-n", "-c", composeStatusPerFileShell).CombinedOutput()
	if err != nil {
		t.Fatalf("compose status shell invalid under %s: %v: %s", shell, err, out)
	}
}
