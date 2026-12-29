package terminal

import (
	"strconv"
	"strings"
	"testing"
)

func TestParseBashHistoryFilePlain(t *testing.T) {
	content := "ls -la\ncd /tmp\npwd\n"
	items := parseBashHistoryFile(content)
	if len(items) != 3 {
		t.Fatalf("len = %d, want 3", len(items))
	}
	if items[0].Command != "pwd" {
		t.Fatalf("newest = %#v", items[0])
	}
	if items[2].Command != "ls -la" {
		t.Fatalf("oldest = %#v", items[2])
	}
}

func TestParseBashHistoryFileWithTimestamp(t *testing.T) {
	content := "#1704067200\nls -la\n#1704067300\ncd /tmp\n"
	items := parseBashHistoryFile(content)
	if len(items) != 2 {
		t.Fatalf("len = %d, want 2", len(items))
	}
	if items[0].Command != "cd /tmp" {
		t.Fatalf("newest = %#v", items[0])
	}
	if items[0].ExecutedAt == nil || items[0].ExecutedAt.Unix() != 1704067300 {
		t.Fatalf("timestamp = %#v", items[0].ExecutedAt)
	}
}

func TestParseBashHistoryFileLimit(t *testing.T) {
	var b strings.Builder
	for i := 1; i <= 600; i++ {
		b.WriteString("cmd")
		b.WriteString(strconv.Itoa(i))
		b.WriteByte('\n')
	}
	items := parseBashHistoryFile(b.String())
	if len(items) != maxCommandHistoryEntries {
		t.Fatalf("len = %d, want %d", len(items), maxCommandHistoryEntries)
	}
	if items[0].Command != "cmd600" {
		t.Fatalf("newest = %#v", items[0])
	}
}
