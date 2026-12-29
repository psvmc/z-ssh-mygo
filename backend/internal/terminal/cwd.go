package terminal

import (
	"path"
	"strings"
)

func normalizeInputLine(line string) string {
	line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
	if i := strings.Index(line, "\x1b[200~"); i >= 0 {
		line = line[i+6:]
	}
	if i := strings.Index(line, "\x1b[201~"); i >= 0 {
		line = line[:i]
	}
	line = stripANSI(line)
	line = stripControlChars(line)
	return strings.TrimSpace(line)
}

func parseLastCommand(chunk string) (cmd, arg string) {
	return parseLastCommandFromEdited(applyTerminalLineEditing(chunk))
}

func parseLastCommandFromEdited(chunk string) (cmd, arg string) {
	lines := strings.Split(chunk, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		line := normalizeInputLine(lines[i])
		if line == "" {
			continue
		}
		if isCompoundShellLine(line) {
			return "", ""
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		switch strings.ToLower(fields[0]) {
		case "cd":
			arg := parseCDArg(line)
			return "cd", arg
		case "icd":
			arg := parseICDArg(line)
			return "cd", arg
		case "pwd":
			// 用户手动输入 pwd，监听其输出同步右侧目录。
			return "pwd", ""
		default:
			return "", ""
		}
	}
	return "", ""
}

func isCompoundShellLine(line string) bool {
	lower := strings.ToLower(line)
	for _, sep := range []string{"&&", "||", ";", "|", "`", "$(", "${", "\n"} {
		if strings.Contains(lower, sep) {
			return true
		}
	}
	return strings.HasPrefix(strings.TrimSpace(line), "(")
}

// parseCDArg 提取 cd 参数。不用 strings.Fields，避免路径中含 Tab（补全）或空格时被截断。
func parseCDArg(line string) string {
	trimmed := strings.TrimSpace(line)
	lower := strings.ToLower(trimmed)
	if lower == "cd" {
		return ""
	}
	if !strings.HasPrefix(lower, "cd") {
		return ""
	}
	rest := trimmed[2:]
	if len(rest) > 0 && rest[0] != ' ' && rest[0] != '\t' {
		return ""
	}
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "--") {
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "--"))
	}
	rest = strings.Trim(rest, `"'`)
	rest = stripControlChars(rest)
	return sanitizeCDArg(rest)
}

// parseICDArg 解析旧版文件面板命令：icd -- /abs/path（仍识别以便同步目录）
func parseICDArg(line string) string {
	trimmed := strings.TrimSpace(line)
	lower := strings.ToLower(trimmed)
	if lower == "icd" {
		return ""
	}
	if !strings.HasPrefix(lower, "icd") {
		return ""
	}
	rest := trimmed[3:]
	if len(rest) > 0 && rest[0] != ' ' && rest[0] != '\t' {
		return ""
	}
	rest = strings.TrimSpace(rest)
	if strings.HasPrefix(rest, "--") {
		rest = strings.TrimSpace(strings.TrimPrefix(rest, "--"))
	}
	rest = strings.Trim(rest, `"'`)
	rest = stripControlChars(rest)
	return sanitizeCDArg(rest)
}

// sanitizeCDArg 去掉误拼进参数里的 "cd " 前缀与控制字符。
func sanitizeCDArg(arg string) string {
	arg = strings.TrimSpace(stripControlChars(arg))
	for {
		lower := strings.ToLower(arg)
		if strings.HasPrefix(lower, "cd ") {
			arg = strings.TrimSpace(arg[3:])
			continue
		}
		break
	}
	return arg
}

func stripControlChars(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 32 || r == 127 {
			return -1
		}
		return r
	}, s)
}

// isValidRemotePath 拒绝含空格、shell 片段等明显非法的远程路径。
func isValidRemotePath(p string) bool {
	p = strings.TrimSpace(p)
	if p == "" || !strings.HasPrefix(p, "/") {
		return false
	}
	if strings.ContainsAny(p, " \t\n\r") {
		return false
	}
	if strings.ContainsAny(p, ";&|`$<>") {
		return false
	}
	return true
}

// cdInputHasTab 判断 cd 输入是否含 Tab 补全。客户端缓冲往往只有补全前缀（如 /da），
// 完整路径由 shell 补全，必须事后从远端读取真实 cwd。

// applyTerminalLineEditing 按退格等编辑语义还原 inputBuf 中的可见命令行。
// inputBuf 只记录客户端原始按键，退格不会自动删除已写入的字符。
func applyTerminalLineEditing(s string) string {
	var out []rune
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch b {
		case '\b', 127:
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		case '\x1b':
			if i+1 < len(s) && s[i+1] == '[' {
				i += 2
				for i < len(s) {
					c := s[i]
					i++
					if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '~' {
						break
					}
				}
				continue
			}
			if i+1 < len(s) && s[i+1] == 'O' {
				i += 2
				continue
			}
		case '\r', '\n', '\t':
			out = append(out, rune(b))
		default:
			if b < 32 {
				continue
			}
			out = append(out, rune(b))
		}
	}
	return string(out)
}

// looksLikeCDAttempt 判断是否为经编辑后仍无法可靠解析的 cd 命令。
func looksLikeCDAttempt(chunk string) bool {
	edited := applyTerminalLineEditing(chunk)
	for _, line := range strings.Split(edited, "\n") {
		line = normalizeInputLine(line)
		if strings.HasPrefix(strings.ToLower(line), "cd") {
			return true
		}
	}
	return false
}

// isEditingCDInput 判断当前未提交的输入是否正在编辑 cd 命令行。
func isEditingCDInput(buf string) bool {
	line := strings.TrimSpace(applyTerminalLineEditing(buf))
	if line == "" {
		return false
	}
	lower := strings.ToLower(line)
	return strings.HasPrefix(lower, "cd") || lower == "c"
}

func cdInputHasTab(chunk string) bool {
	return strings.Contains(applyTerminalLineEditing(chunk), "\t")
}

// cdInputNeedsPWDSync 判断 cd 是否必须注入 pwd 才能可靠同步目录。
func cdInputNeedsPWDSync(rawChunk, arg, target string) bool {
	if cdInputHasTab(rawChunk) {
		return true
	}
	if !canResolveCDStatically(arg) {
		return true
	}
	if !isValidRemotePath(target) {
		return true
	}
	return false
}

// canResolveCDStatically 判断 cd 目标是否可不依赖 shell 注入 pwd 来同步。
// 仅 cd - 与含 $ 的变量路径需要 pwd 兜底。
func canResolveCDStatically(arg string) bool {
	arg = sanitizeCDArg(strings.TrimSpace(arg))
	if arg == "-" {
		return false
	}
	if strings.ContainsAny(arg, "$ \t") {
		return false
	}
	return true
}

func resolveCD(current, home, arg string) string {
	current = normalizeRemotePath(current)
	home = normalizeRemotePath(home)
	arg = sanitizeCDArg(arg)
	if arg == "" || arg == "~" {
		return home
	}
	if strings.HasPrefix(arg, "~/") {
		return normalizeRemotePath(path.Join(home, arg[2:]))
	}
	if strings.HasPrefix(arg, "/") {
		return normalizeRemotePath(arg)
	}
	return normalizeRemotePath(path.Join(current, arg))
}
