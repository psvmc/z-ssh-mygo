package terminal

import (
	"fmt"
	"strconv"
	"strings"
)

// DirUsageEntry 目录/文件占用条目
type DirUsageEntry struct {
	Path   string `json:"path"`
	Size   string `json:"size"`
	SizeKB int64  `json:"size_kb"`
	Kind   string `json:"kind"` // dir | file
}

func (m *Manager) GetDirUsageTop(sessionID, dirPath string) ([]DirUsageEntry, int64, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, 0, err
	}
	dirPath = normalizeRemotePath(dirPath)

	escaped := shellSingleQuote(dirPath)
	cmd := buildDirUsageWithKindCommand(dirPath, escaped)
	out := runCommandOutput(sess, cmd)
	if strings.TrimSpace(out) == "" {
		return nil, 0, fmt.Errorf("无法读取目录占用，请检查路径是否存在或有访问权限")
	}
	items, _ := parseDirUsageOutputWithKind(out, dirPath)
	totalKB := getDirTotalSizeKB(sess, escaped)
	if totalKB == 0 && len(items) > 0 {
		for _, e := range items {
			totalKB += e.SizeKB
		}
	}
	return items, totalKB, nil
}

func getDirTotalSizeKB(sess *Session, escaped string) int64 {
	cmd := fmt.Sprintf(`du -sk %s 2>/dev/null | awk '{print $1}'`, escaped)
	out := strings.TrimSpace(runCommandOutput(sess, cmd))
	if out == "" {
		cmd = fmt.Sprintf(`du -k %s 2>/dev/null | awk '{print $1}'`, escaped)
		out = strings.TrimSpace(runCommandOutput(sess, cmd))
	}
	kb, err := strconv.ParseInt(out, 10, 64)
	if err != nil || kb < 0 {
		return 0
	}
	return kb
}

// buildDirUsageCommand 生成命令：统计直属目录/文件占用并按大小排序。
func buildDirUsageCommand(dirPath, escaped string) string {
	return buildDirUsageDuOnly(dirPath, escaped) + ` | sort -rn`
}

func buildDirUsageDuOnly(dirPath, escaped string) string {
	// find 枚举一级子项；du 须 --max-depth=0/-s，否则会对子目录递归展开出深层路径。
	findBase := fmt.Sprintf(
		`find %s -maxdepth 1 -mindepth 1 \( -type d -o -type f \)`,
		escaped,
	)
	if dirPath == "/" {
		findBase = fmt.Sprintf(
			`find %s -maxdepth 1 -mindepth 1 \( -path '/proc' -o -path '/sys' -o -path '/dev' \) -prune -o \( -type d -o -type f \)`,
			escaped,
		)
	}
	findDu := fmt.Sprintf(
		`(%s -exec du --max-depth=0 -k {} + 2>/dev/null || %s -exec du -sk {} + 2>/dev/null)`,
		findBase, findBase,
	)
	fallback := fmt.Sprintf(
		`(du --max-depth=1 -k %s 2>/dev/null || du -k --max-depth=1 %s 2>/dev/null)`,
		escaped, escaped,
	)
	if dirPath == "/" {
		fallback = fmt.Sprintf(
			`(du --max-depth=1 -k --exclude=/proc --exclude=/sys --exclude=/dev %s 2>/dev/null || du --max-depth=1 -k %s 2>/dev/null || du -k --max-depth=1 %s 2>/dev/null)`,
			escaped, escaped, escaped,
		)
	}
	return fmt.Sprintf(`(%s || %s)`, findDu, fallback)
}

// buildDirUsageWithKindCommand du 一级子项（直属目录/文件）并标注 dir/file。
func buildDirUsageWithKindCommand(dirPath, escaped string) string {
	du := buildDirUsageDuOnly(dirPath, escaped)
	return fmt.Sprintf(
		`%s | while IFS="$(printf '\t')" read -r size p; do [ -z "$p" ] && continue; if [ -d "$p" ]; then k=dir; elif [ -f "$p" ]; then k=file; else k=dir; fi; printf '%%s\t%%s\t%%s\n' "$size" "$p" "$k"; done | sort -rn`,
		du,
	)
}

func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'"\''"`) + "'"
}

func parseDirUsageOutput(out, basePath string) ([]DirUsageEntry, int64) {
	return parseDirUsageOutputWithKind(out, basePath)
}

func parseDirUsageOutputWithKind(out, basePath string) ([]DirUsageEntry, int64) {
	out = strings.TrimSpace(out)
	if out == "" {
		return nil, 0
	}
	basePath = normalizeRemotePath(basePath)

	var entries []DirUsageEntry
	var totalKB int64
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		entry, ok := parseDirUsageLineWithKind(line)
		if !ok {
			continue
		}
		entryPath := normalizeRemotePath(entry.Path)
		if entryPath == basePath {
			totalKB = entry.SizeKB
			continue
		}
		if !isDirectChildOf(basePath, entryPath) {
			continue
		}
		entries = append(entries, entry)
	}
	if len(entries) == 0 {
		return nil, totalKB
	}
	if totalKB == 0 {
		for _, e := range entries {
			totalKB += e.SizeKB
		}
	}
	return entries, totalKB
}

// isDirectChildOf 判断 entryPath 是否为 basePath 的一级直属子项。
func isDirectChildOf(basePath, entryPath string) bool {
	basePath = normalizeRemotePath(basePath)
	entryPath = normalizeRemotePath(entryPath)
	if entryPath == basePath {
		return false
	}
	if basePath == "/" {
		rest := strings.TrimPrefix(entryPath, "/")
		return rest != "" && !strings.Contains(rest, "/")
	}
	prefix := basePath + "/"
	if !strings.HasPrefix(entryPath, prefix) {
		return false
	}
	rest := strings.TrimPrefix(entryPath, prefix)
	return rest != "" && !strings.Contains(rest, "/")
}

func parseDirUsageLineWithKind(line string) (DirUsageEntry, bool) {
	parts := strings.Split(line, "\t")
	if len(parts) < 3 {
		entry, ok := parseDirUsageLine(line)
		if ok && entry.Kind == "" {
			entry.Kind = "dir"
		}
		return entry, ok
	}
	sizePart := strings.TrimSpace(parts[0])
	pathPart := strings.TrimSpace(strings.Join(parts[1:len(parts)-1], "\t"))
	kind := strings.TrimSpace(parts[len(parts)-1])
	sizeKB, err := strconv.ParseInt(sizePart, 10, 64)
	if err != nil || pathPart == "" {
		return DirUsageEntry{}, false
	}
	if kind != "file" {
		kind = "dir"
	}
	return DirUsageEntry{
		Path:   pathPart,
		SizeKB: sizeKB,
		Size:   formatSizeKB(sizeKB),
		Kind:   kind,
	}, true
}

func parseDirUsageLine(line string) (DirUsageEntry, bool) {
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
	sizeKB, err := strconv.ParseInt(sizePart, 10, 64)
	if err != nil {
		return DirUsageEntry{}, false
	}
	if pathPart == "" {
		return DirUsageEntry{}, false
	}
	return DirUsageEntry{
		Path:   pathPart,
		SizeKB: sizeKB,
		Size:   formatSizeKB(sizeKB),
		Kind:   "dir",
	}, true
}

func formatSizeKB(kb int64) string {
	if kb < 1024 {
		return fmt.Sprintf("%d KB", kb)
	}
	mb := float64(kb) / 1024
	if mb < 1024 {
		return fmt.Sprintf("%.1f MB", mb)
	}
	return fmt.Sprintf("%.2f GB", mb/1024)
}
