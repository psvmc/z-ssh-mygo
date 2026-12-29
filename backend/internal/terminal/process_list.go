package terminal

import (
	"fmt"
	"strconv"
	"strings"
)

// ProcessEntry 进程信息
type ProcessEntry struct {
	PID           int64   `json:"pid"`
	User          string  `json:"user"`
	Name          string  `json:"name"`
	Command       string  `json:"command,omitempty"`
	State         string  `json:"state,omitempty"`
	MemoryMB      float64 `json:"memory_mb,omitempty"`
	MemoryPercent float64 `json:"memory_percent,omitempty"`
	CPUPercent    float64 `json:"cpu_percent,omitempty"`
}

func (m *Manager) ListProcesses(sessionID, sortBy string, limit int) ([]ProcessEntry, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	sortKey := "-rss"
	if sortBy == "cpu" {
		sortKey = "-%cpu"
	}
	cmd := fmt.Sprintf(
		`ps -eo pid,user,rss,pcpu,pmem,stat,comm,args --sort=%s --no-headers 2>/dev/null | head -%d`,
		sortKey, limit,
	)
	out := runCommandOutput(sess, cmd)
	items := parseProcessListOutput(out)
	if items == nil {
		items = []ProcessEntry{}
	}
	return items, nil
}

func (m *Manager) KillProcess(sessionID string, pid int64, signal string) error {
	if pid <= 1 {
		return fmt.Errorf("无效的进程 ID")
	}
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	sig := "TERM"
	if signal == "KILL" || signal == "9" {
		sig = "9"
	}
	cmd := fmt.Sprintf(`kill -%s %d 2>&1`, sig, pid)
	out, err := runCommandCombined(sess, cmd)
	if err != nil {
		msg := strings.TrimSpace(out)
		if msg == "" {
			msg = err.Error()
		}
		return fmt.Errorf("%s", msg)
	}
	return nil
}

func parseProcessListOutput(out string) []ProcessEntry {
	if out == "" {
		return nil
	}
	var items []ProcessEntry
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 7 {
			continue
		}
		pid, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		rss, _ := strconv.ParseFloat(fields[2], 64)
		pcpu, _ := strconv.ParseFloat(fields[3], 64)
		pmem, _ := strconv.ParseFloat(fields[4], 64)
		name, command := splitProcessNameCommand(fields[6:])
		items = append(items, ProcessEntry{
			PID:           pid,
			User:          fields[1],
			MemoryMB:      rss / 1024,
			CPUPercent:    pcpu,
			MemoryPercent: pmem,
			State:         fields[5],
			Name:          name,
			Command:       command,
		})
	}
	return items
}
