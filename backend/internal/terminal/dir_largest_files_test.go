package terminal

import (
	"strings"
	"testing"
)

func TestParseLargestFilesOutputBytes(t *testing.T) {
	out := "1048576\t/data/app/logs/error.log\n524288\t/data/app/db.sqlite\n"
	items := parseLargestFilesOutput(out, false)
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(items))
	}
	if items[0].Path != "/data/app/logs/error.log" || items[0].SizeKB != 1024 {
		t.Fatalf("unexpected first item: %+v", items[0])
	}
}

func TestParseLargestFilesOutputKB(t *testing.T) {
	out := "2048\t/var/log/syslog\n1024\t/var/log/auth.log\n"
	items := parseLargestFilesOutput(out, true)
	if len(items) != 2 || items[0].SizeKB != 2048 {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestBuildFindLargestFilesCommandsRoot(t *testing.T) {
	findCmd, duCmd := buildFindLargestFilesCommands("/", "'/'", 20)
	if !strings.Contains(findCmd, "/proc") || !strings.Contains(findCmd, "-printf") {
		t.Fatalf("unexpected find cmd: %s", findCmd)
	}
	if !strings.Contains(duCmd, "du -k") {
		t.Fatalf("unexpected du cmd: %s", duCmd)
	}
}
