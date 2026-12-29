package terminal

import (
	"fmt"
	"strconv"
	"strings"
)

// GetDirLargestFiles 列出目录下占用最大的文件（Top N）
func (m *Manager) GetDirLargestFiles(sessionID, dirPath string, limit int) ([]DirUsageEntry, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	dirPath = normalizeRemotePath(dirPath)
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	escaped := shellSingleQuote(dirPath)
	findCmd, duCmd := buildFindLargestFilesCommands(dirPath, escaped, limit)

	out := strings.TrimSpace(runCommandOutput(sess, findCmd))
	sizeInKB := false
	if out == "" {
		out = strings.TrimSpace(runCommandOutput(sess, duCmd))
		sizeInKB = true
	}
	if out == "" {
		return nil, fmt.Errorf("未找到文件，请检查路径是否存在或有访问权限")
	}

	items := parseLargestFilesOutput(out, sizeInKB)
	if len(items) == 0 {
		return nil, fmt.Errorf("未找到可统计的文件")
	}
	return items, nil
}

func buildFindLargestFilesCommands(dirPath, escaped string, limit int) (findCmd, duCmd string) {
	duCmd = fmt.Sprintf(
		`find %s -type f -exec du -k {} + 2>/dev/null | sort -rn | head -n %d`,
		escaped, limit,
	)
	if dirPath == "/" {
		findCmd = fmt.Sprintf(
			`find %s \( -path /proc -o -path /sys -o -path /dev \) -prune -o -type f -printf '%%s\t%%p\n' -print 2>/dev/null | sort -rn | head -n %d`,
			escaped, limit,
		)
		return findCmd, duCmd
	}
	findCmd = fmt.Sprintf(
		`find %s -type f -printf '%%s\t%%p\n' 2>/dev/null | sort -rn | head -n %d`,
		escaped, limit,
	)
	return findCmd, duCmd
}

func parseLargestFilesOutput(out string, sizeInKB bool) []DirUsageEntry {
	out = strings.TrimSpace(out)
	if out == "" {
		return nil
	}

	var entries []DirUsageEntry
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		entry, ok := parseLargestFileLine(line, sizeInKB)
		if !ok {
			continue
		}
		entries = append(entries, entry)
	}
	return entries
}

func parseLargestFileLine(line string, sizeInKB bool) (DirUsageEntry, bool) {
	tab := strings.LastIndex(line, "\t")
	var sizePart, pathPart string
	if tab >= 0 {
		sizePart = strings.TrimSpace(line[:tab])
		pathPart = strings.TrimSpace(line[tab+1:])
	} else {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			return DirUsageEntry{}, false
		}
		sizePart = fields[0]
		pathPart = strings.Join(fields[1:], " ")
	}
	rawSize, err := strconv.ParseInt(sizePart, 10, 64)
	if err != nil || rawSize < 0 || pathPart == "" {
		return DirUsageEntry{}, false
	}

	var sizeKB int64
	if sizeInKB {
		sizeKB = rawSize
	} else {
		sizeKB = (rawSize + 1023) / 1024
	}
	return DirUsageEntry{
		Path:   pathPart,
		SizeKB: sizeKB,
		Size:   formatSizeKB(sizeKB),
		Kind:   "file",
	}, true
}
