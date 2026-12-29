package terminal

import (
	"fmt"
	"regexp"
	"strings"
)

// NetDiagResult 网络诊断结果
type NetDiagResult struct {
	Action  string `json:"action"`
	Target  string `json:"target,omitempty"`
	Output  string `json:"output"`
	Success bool   `json:"success"`
}

var (
	hostPattern = regexp.MustCompile(`^[a-zA-Z0-9._-]+$`)
	urlPattern  = regexp.MustCompile(`^https?://`)
)

func (m *Manager) RunNetworkDiag(sessionID, action, target, url string) (*NetDiagResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}

	action = strings.TrimSpace(strings.ToLower(action))
	result := &NetDiagResult{Action: action}

	switch action {
	case "ping":
		target = strings.TrimSpace(target)
		if target == "" {
			return nil, fmt.Errorf("请填写目标主机或 IP")
		}
		if !isSafeHostTarget(target) {
			return nil, fmt.Errorf("目标地址包含非法字符")
		}
		result.Target = target
		cmd := fmt.Sprintf(`ping -c 4 -W 2 %s 2>&1 || ping -n 4 %s 2>&1`, shellSingleQuote(target), shellSingleQuote(target))
		out, err := runCommandCombined(sess, cmd)
		result.Output = out
		result.Success = err == nil && strings.Contains(strings.ToLower(out), "bytes from")
		if result.Output == "" && err != nil {
			result.Output = err.Error()
		}
	case "dns":
		target = strings.TrimSpace(target)
		if target == "" {
			return nil, fmt.Errorf("请填写域名")
		}
		if !isSafeHostTarget(target) {
			return nil, fmt.Errorf("域名包含非法字符")
		}
		result.Target = target
		cmd := fmt.Sprintf(
			`(getent hosts %s 2>/dev/null || nslookup %s 2>/dev/null || dig +short %s 2>/dev/null) 2>&1`,
			shellSingleQuote(target), shellSingleQuote(target), shellSingleQuote(target),
		)
		out, _ := runCommandCombined(sess, cmd)
		result.Output = out
		result.Success = strings.TrimSpace(out) != "" && !strings.Contains(strings.ToLower(out), "not found")
	case "http":
		url = strings.TrimSpace(url)
		if url == "" {
			url = strings.TrimSpace(target)
		}
		if url == "" {
			return nil, fmt.Errorf("请填写 URL")
		}
		if !urlPattern.MatchString(url) {
			url = "http://" + url
		}
		if !isSafeHTTPURL(url) {
			return nil, fmt.Errorf("URL 格式无效")
		}
		result.Target = url
		cmd := fmt.Sprintf(
			`curl -o /dev/null -s -w 'HTTP %%{http_code}\n耗时: %%{time_total}s\n' --connect-timeout 8 --max-time 15 %s 2>&1`,
			shellSingleQuote(url),
		)
		out, err := runCommandCombined(sess, cmd)
		result.Output = out
		result.Success = err == nil && strings.Contains(out, "HTTP")
		if result.Output == "" && err != nil {
			result.Output = err.Error()
		}
	case "routes":
		cmd := `ip route 2>/dev/null || route -n 2>/dev/null || netstat -rn 2>/dev/null`
		out, _ := runCommandCombined(sess, cmd)
		result.Output = out
		result.Success = strings.TrimSpace(out) != ""
	default:
		return nil, fmt.Errorf("不支持的诊断类型: %s", action)
	}

	if result.Output == "" {
		result.Output = "（无输出）"
	}
	return result, nil
}

func isSafeHostTarget(s string) bool {
	if s == "" || len(s) > 253 {
		return false
	}
	for _, part := range strings.Split(s, ".") {
		if part == "" {
			continue
		}
		if !hostPattern.MatchString(part) {
			return false
		}
	}
	return true
}

func isSafeHTTPURL(s string) bool {
	if !urlPattern.MatchString(s) {
		return false
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(s, "https://"), "http://")
	host := rest
	if idx := strings.IndexAny(host, "/:?#"); idx >= 0 {
		host = host[:idx]
	}
	if host == "" {
		return false
	}
	host = strings.Trim(host, "[]")
	if strings.Contains(host, ":") {
		host = strings.Split(host, ":")[0]
	}
	return isSafeHostTarget(host) || strings.Count(host, ".") >= 1
}
