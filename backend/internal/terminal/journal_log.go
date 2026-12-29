package terminal

import (
	"fmt"
	"strconv"
	"strings"
)

// JournalLogResult journalctl 输出
type JournalLogResult struct {
	Lines string `json:"lines"`
}

func (m *Manager) GetJournalLogs(sessionID, unit, priority, since string, lines int) (*JournalLogResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	if lines <= 0 || lines > 2000 {
		lines = 200
	}

	parts := []string{"journalctl", "--no-pager", "-o", "short-iso", "-n", strconv.Itoa(lines)}
	unit = strings.TrimSpace(unit)
	if unit != "" {
		parts = append(parts, "-u", shellSingleQuote(unit))
	}
	priority = strings.TrimSpace(priority)
	if priority != "" && priority != "all" {
		parts = append(parts, "-p", priority)
	}
	since = strings.TrimSpace(since)
	if since != "" {
		parts = append(parts, "--since", shellSingleQuote(since))
	}

	cmd := strings.Join(parts, " ")
	cmd += " 2>&1"
	out := runCommandOutput(sess, cmd)
	if out == "" {
		check := runCommandOutput(sess, `command -v journalctl 2>/dev/null`)
		if check == "" {
			return nil, fmt.Errorf("当前系统未安装 systemd journalctl")
		}
	}
	return &JournalLogResult{Lines: out}, nil
}
