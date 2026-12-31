package terminal

import (
	"fmt"
	"strings"
	"testing"
)

func TestCPUSample(t *testing.T) {
	cpu, rows, pids, err := parseCPUSample("cpu 400 200 4\n23 25 worker\n17 150 app (server)\n1 0 idle\nbad row")
	if err != nil || cpu.UsagePercent != 50 || len(rows) != 2 || pids[0] != 17 || rows[0].Name != "app (server)" || rows[0].CPUPercent != 150 || rows[1].CPUPercent != 25 {
		t.Fatalf("cpu=%v rows=%v pids=%v error=%v", cpu, rows, pids, err)
	}
	for _, raw := range []string{"", "cpu 0 0 4", "cpu 100 0 0", "cpu 100 bad 1"} {
		if _, _, _, err := parseCPUSample(raw); err == nil {
			t.Errorf("accepted invalid sample %q", raw)
		}
	}
}

func TestCPUSampleRankingLimit(t *testing.T) {
	var buf strings.Builder
	buf.WriteString("cpu 400 100 4\n")
	for i := 1; i <= 15; i++ {
		fmt.Fprintf(&buf, "%d %d worker\n", i, i)
	}
	_, rows, pids, err := parseCPUSample(buf.String())
	if err != nil || len(rows) != 10 || pids[0] != 15 || pids[9] != 6 {
		t.Fatalf("pids=%v error=%v", pids, err)
	}
}
