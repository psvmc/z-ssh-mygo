package terminal

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseFreeOutput(t *testing.T) {
	out := "              total        used        free      shared  buff/cache   available\n" +
		"Mem:            7980        1234        3456         123        3290        6410\n" +
		"Swap:           2048         100        1948\n"
	got := parseFreeOutput(out)
	if got.TotalMB != 7980 || got.UsedMB != 1234 || got.AvailableMB != 6410 {
		t.Fatalf("unexpected memory overview: %+v", got)
	}
	if got.SwapTotalMB != 2048 || got.SwapUsedMB != 100 || got.SwapFreeMB != 1948 {
		t.Fatalf("unexpected swap overview: %+v", got)
	}
	if got.UsagePercent != 19.67 || got.SwapPercent != 4.88 {
		t.Fatalf("unexpected percent: mem=%v swap=%v", got.UsagePercent, got.SwapPercent)
	}
}

func TestParseSwaponOutput(t *testing.T) {
	out := "Filename\t\tType\t\tSize\tUsed\tPriority\n" +
		"/dev/sda2        partition\t2097148\t0\t-2\n" +
		"/swapfile        file\t1048572\t102400\t-3\n"
	got := parseSwaponOutput(out)
	if len(got) != 2 {
		t.Fatalf("len(swaps) = %d, want 2", len(got))
	}
	if got[0].Filename != "/dev/sda2" || got[0].SizeMB != 2048 || got[0].Priority != -2 {
		t.Fatalf("unexpected first swap: %+v", got[0])
	}
	if got[1].Type != "file" || got[1].UsedMB != 100 || got[1].Priority != -3 {
		t.Fatalf("unexpected second swap: %+v", got[1])
	}
}

func TestParseOOMEvents(t *testing.T) {
	out := "[Thu Dec 24 10:00:00 2026] kernel: Out of memory: Killed process 1234 (java) total-vm:4096kB\n" +
		"[Thu Dec 24 11:00:00 2026] kernel: Memory cgroup out of memory: Killed process 5678 (mysqld)\n"
	got := parseOOMEvents(out)
	if len(got) != 2 {
		t.Fatalf("len(events) = %d, want 2", len(got))
	}
	if got[0].PID != 5678 || got[0].Process != "mysqld" || got[0].Time != "Thu Dec 24 11:00:00 2026" {
		t.Fatalf("newest event should come first: %+v", got[0])
	}
	if got[1].PID != 1234 || got[1].Process != "java" {
		t.Fatalf("unexpected older event: %+v", got[1])
	}
}

func TestParseTimedatectlOutputs(t *testing.T) {
	show := "Timezone=Asia/Shanghai\nNTP=yes\nNTPSynchronized=yes\nNTPService=active\nRTCInLocalTZ=no\n"
	result := &TimeInfoResult{}
	parseTimedatectlShow(show, result)
	if result.Timezone != "Asia/Shanghai" || result.NTPEnabled != "yes" ||
		result.NTPSynced != "yes" || result.RTCInLocalTZ != "no" || result.NTPService != "active" {
		t.Fatalf("unexpected show result: %+v", result)
	}

	status := "               Local time: Thu 2026-12-24 20:00:00 CST\n" +
		"         Time zone: Asia/Shanghai (CST, +0800)\n" +
		"       NTP enabled: yes\n" +
		"  NTP synchronized: no\n" +
		"   RTC in local TZ: no\n"
	fallback := &TimeInfoResult{}
	parseTimedatectlStatus(status, fallback)
	if fallback.Timezone != "Asia/Shanghai" || fallback.NTPEnabled != "yes" || fallback.NTPSynced != "no" {
		t.Fatalf("unexpected status result: %+v", fallback)
	}
}

func TestValidNTPServer(t *testing.T) {
	tests := []struct {
		server string
		want   bool
	}{
		{"pool.ntp.org", true},
		{"192.168.1.10", true},
		{"ntp1.local,ntp2.local", true},
		{"time.cloudflare.com:123", true},
		{"", false},
		{"pool.ntp.org; rm -rf /", false},
		{"a b", false},
		{"pool.ntp.org\n", false},
	}
	for _, tt := range tests {
		if got := validNTPServer.MatchString(tt.server); got != tt.want {
			t.Fatalf("validNTPServer(%q) = %v, want %v", tt.server, got, tt.want)
		}
	}
}

func TestChronyInstallCommand(t *testing.T) {
	for _, pm := range []string{"apt-get", "dnf", "yum", "apk"} {
		cmd, err := chronyInstallCommand(pm)
		if err != nil || !strings.Contains(cmd, "chrony") {
			t.Fatalf("chronyInstallCommand(%q) = (%q, %v)", pm, cmd, err)
		}
	}
	if _, err := chronyInstallCommand("unknown"); err == nil {
		t.Fatal("chronyInstallCommand should fail for unknown package manager")
	}
}

func TestIsAuthOrPermissionError(t *testing.T) {
	tests := []struct {
		text string
		want bool
	}{
		{"Failed to set time zone: GDBus.Error:org.freedesktop.DBus.Error.InteractiveAuthorizationRequired: Interactive authentication required.", true},
		{"Failed to set time zone: Permission denied", true},
		{"sftp: Create \"/etc/x\": permission denied", true},
		{"Failed to set time zone: Invalid time zone 'Bad/Zone'", false},
	}
	for _, tt := range tests {
		if got := isAuthOrPermissionError(tt.text); got != tt.want {
			t.Fatalf("isAuthOrPermissionError(%q) = %v, want %v", tt.text, got, tt.want)
		}
	}
}

func TestParseNTPOffsets(t *testing.T) {
	chrony := "Reference ID    : 00000000 ()\nLast offset     : +0.000123456 seconds\n"
	if got := parseChronyOffset(chrony); got != "+0.000123456 seconds" {
		t.Fatalf("parseChronyOffset() = %q", got)
	}
	timesync := " Offset: -12.345ms\n"
	if got := parseTimesyncOffset(timesync); !reflect.DeepEqual(got, "-12.345 ms") {
		t.Fatalf("parseTimesyncOffset() = %q", got)
	}
}
