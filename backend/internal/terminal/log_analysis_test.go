package terminal

import "testing"

func TestParseLogIssuesSpaceSeparatedSpringTime(t *testing.T) {
	text := `2026-04-29 17:10:18.361  WARN 12142 --- [AMQP Connection 192.168.1.15:5672] c.r.c.impl.ForgivingExceptionHandler     : An unexpected connection driver error occurred (Exception message: Connection reset)`

	items := parseLogIssues(text)
	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}
	if items[0].Level != "WARN" {
		t.Fatalf("expected WARN, got %s", items[0].Level)
	}
	if items[0].Message != "An unexpected connection driver error occurred (Exception message: Connection reset)" {
		t.Fatalf("unexpected message: %q", items[0].Message)
	}
	if items[0].Count != 1 {
		t.Fatalf("expected count 1, got %d", items[0].Count)
	}
}
