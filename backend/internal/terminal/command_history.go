package terminal

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const maxCommandHistoryEntries = 500

// bashHistoryReadCmd 读取用户 bash 历史文件最近条目。
const bashHistoryReadCmd = "tail -n 500 \"$HOME/.bash_history\" 2>/dev/null"

// CommandHistoryEntry ~/.bash_history 中的一条命令。
type CommandHistoryEntry struct {
	Command    string     `json:"command"`
	ExecutedAt *time.Time `json:"executed_at,omitempty"`
}

var bashHistoryTimestamp = regexp.MustCompile(`^#(\d+)\s*$`)

func parseBashHistoryFile(content string) []CommandHistoryEntry {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	var items []CommandHistoryEntry
	var pendingTS *time.Time

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}

		if m := bashHistoryTimestamp.FindStringSubmatch(line); len(m) == 2 {
			if ts, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				t := time.Unix(ts, 0)
				pendingTS = &t
			}
			continue
		}

		if strings.HasPrefix(line, "#") {
			continue
		}

		items = append(items, CommandHistoryEntry{
			Command:    line,
			ExecutedAt: pendingTS,
		})
		pendingTS = nil
	}

	if len(items) > maxCommandHistoryEntries {
		items = items[len(items)-maxCommandHistoryEntries:]
	}

	n := len(items)
	out := make([]CommandHistoryEntry, n)
	for i := 0; i < n; i++ {
		out[i] = items[n-1-i]
	}
	return out
}

// FetchCommandHistory 读取 ~/.bash_history，最新条目在前。
func (s *Session) FetchCommandHistory() ([]CommandHistoryEntry, error) {
	output, err := s.RunCommand(bashHistoryReadCmd)
	trimmed := strings.TrimSpace(output)
	if trimmed == "" {
		if err != nil {
			return nil, fmt.Errorf("读取 ~/.bash_history 失败: %v", err)
		}
		return nil, nil
	}
	return parseBashHistoryFile(trimmed), nil
}
