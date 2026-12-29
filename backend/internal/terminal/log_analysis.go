package terminal

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type LogAnalysisItem struct {
	Level   string `json:"level"`
	Message string `json:"message"`
	Count   int    `json:"count"`
}

type LogAnalysisResult struct {
	File  string            `json:"file"`
	Lines int               `json:"lines"`
	Items []LogAnalysisItem `json:"items"`
}

var springLogStart = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:T|\s+)\d{2}:\d{2}:\d{2}\.\d+(?:Z|[+-]\d{2}:\d{2})?\s+(ERROR|WARN)\b.*?(?:\s:\s(.*))?$`)
var anyLogStart = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(?:T|\s+)\d{2}:\d{2}:\d{2}`)

func (m *Manager) AnalyzeLogFile(sessionID, remotePath string, lines int) (*LogAnalysisResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	remotePath = normalizeRemotePath(remotePath)
	info, err := sess.SFTP.Stat(remotePath)
	if err != nil {
		return nil, fmt.Errorf("文件不存在: %s", remotePath)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("请选择日志文件")
	}
	if lines <= 0 {
		lines = 2000
	}
	if lines > 20000 {
		lines = 20000
	}

	cmd := fmt.Sprintf("tail -n %d -- %s 2>/dev/null", lines, shellQuote(remotePath))
	out, err := runCommandCombined(sess, cmd)
	if err != nil && strings.TrimSpace(out) == "" {
		return nil, err
	}
	items := parseLogIssues(out)
	return &LogAnalysisResult{
		File:  remotePath,
		Lines: lines,
		Items: items,
	}, nil
}

func parseLogIssues(text string) []LogAnalysisItem {
	type aggregate struct {
		level   string
		message string
		count   int
	}
	seen := map[string]*aggregate{}
	var currentLevel, currentMessage string
	var currentStackFirst string

	flush := func() {
		if currentLevel == "" {
			return
		}
		message := strings.TrimSpace(currentMessage)
		if currentStackFirst != "" {
			message = message + "\n" + currentStackFirst
		}
		message = normalizeLogMessage(message)
		if message == "" {
			message = currentLevel
		}
		key := currentLevel + "\x00" + message
		if item := seen[key]; item != nil {
			item.count++
		} else {
			seen[key] = &aggregate{level: currentLevel, message: message, count: 1}
		}
		currentLevel = ""
		currentMessage = ""
		currentStackFirst = ""
	}

	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimRight(raw, "\r")
		if match := springLogStart.FindStringSubmatch(line); len(match) > 0 {
			flush()
			currentLevel = match[1]
			if len(match) > 2 {
				currentMessage = match[2]
			}
			continue
		}
		if anyLogStart.MatchString(line) {
			flush()
			continue
		}
		if currentLevel != "" && currentStackFirst == "" {
			trimmed := strings.TrimSpace(line)
			if strings.Contains(trimmed, "Exception") || strings.Contains(trimmed, "Error") {
				currentStackFirst = trimmed
			}
		}
	}
	flush()

	items := make([]LogAnalysisItem, 0, len(seen))
	for _, item := range seen {
		items = append(items, LogAnalysisItem{
			Level:   item.level,
			Message: item.message,
			Count:   item.count,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Count != items[j].Count {
			return items[i].Count > items[j].Count
		}
		if items[i].Level != items[j].Level {
			return items[i].Level < items[j].Level
		}
		return items[i].Message < items[j].Message
	})
	return items
}

func normalizeLogMessage(message string) string {
	message = strings.TrimSpace(message)
	message = regexp.MustCompile(`\b\d{4}-\d{2}-\d{2}(?:T|\s+)\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})?`).ReplaceAllString(message, "<time>")
	message = regexp.MustCompile(`\b\d+\b`).ReplaceAllStringFunc(message, func(s string) string {
		if len(s) >= 5 {
			return "<num>"
		}
		return s
	})
	message = strings.Join(strings.Fields(message), " ")
	message = strings.ReplaceAll(message, "\\n", "\n")
	return strings.TrimSpace(message)
}

func parseTailLines(value string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(value))
	return n
}
