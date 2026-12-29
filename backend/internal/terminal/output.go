package terminal

import (
	"bytes"
	"regexp"
	"strings"
	"time"
)

var ansiEscape = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]|\x1b\][^\x07]*\x07|\x1b[@-Z\\-_]|\x1b.`)
var pwdPathLine = regexp.MustCompile(`^(/[^\s\x00-\x1f\x7f]+)$`)

func stripANSI(s string) string {
	return ansiEscape.ReplaceAllString(s, "")
}

// nextLineBreak 返回输出缓冲区中下一行分隔符位置（\n 或 \r）。
func nextLineBreak(buf []byte) int {
	n := bytes.IndexByte(buf, '\n')
	r := bytes.IndexByte(buf, '\r')
	switch {
	case n < 0:
		return r
	case r < 0:
		return n
	default:
		if r < n {
			return r
		}
		return n
	}
}

// extractPWDLine 从终端输出行解析 pwd 路径
func extractPWDLine(line string) string {
	line = strings.TrimSpace(stripANSI(line))
	if line == "" {
		return ""
	}
	if idx := strings.Index(line, "\r"); idx >= 0 {
		line = line[:idx]
	}
	line = strings.TrimSpace(line)

	if m := pwdPathLine.FindStringSubmatch(line); len(m) > 1 {
		p := normalizeRemotePath(m[1])
		if !isValidRemotePath(p) {
			return ""
		}
		return p
	}
	return ""
}

func (s *Session) cwdConn(conn MessageWriter) MessageWriter {
	if conn != nil {
		return conn
	}
	return s.getWebSocket()
}

var altScreenEnterSeqs = [][]byte{
	[]byte("\x1b[?1049h"), []byte("\x1b[?1047h"), []byte("\x1b[?47h"),
}
var altScreenLeaveSeqs = [][]byte{
	[]byte("\x1b[?1049l"), []byte("\x1b[?1047l"), []byte("\x1b[?47l"),
}

// stripAltScreenSeqs 移除备用屏幕切换序列。
// 这会让 vim/less/top 等程序的输出停留在正常回滚缓冲区中，
// 方便用户用鼠标滚动查看和选择文本，与 vim 的 set t_ti= t_te= 效果一致。
func stripAltScreenSeqs(data []byte) []byte {
	for _, seq := range altScreenEnterSeqs {
		data = bytes.ReplaceAll(data, seq, nil)
	}
	for _, seq := range altScreenLeaveSeqs {
		data = bytes.ReplaceAll(data, seq, nil)
	}
	return data
}

// trackAltScreen 根据输出中的备用屏幕切换序列更新会话状态。
// vim、less、top 等全屏程序会进入备用屏幕，期间不应向其注入 pwd。
// 调用方需持有 s.outMu。
func (s *Session) trackAltScreen(data []byte) {
	enterIdx, leaveIdx := -1, -1
	for _, seq := range altScreenEnterSeqs {
		if i := bytes.LastIndex(data, seq); i > enterIdx {
			enterIdx = i
		}
	}
	for _, seq := range altScreenLeaveSeqs {
		if i := bytes.LastIndex(data, seq); i > leaveIdx {
			leaveIdx = i
		}
	}
	if enterIdx == -1 && leaveIdx == -1 {
		return
	}
	s.altScreen = enterIdx > leaveIdx
}

func (s *Session) inAltScreen() bool {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	return s.altScreen
}

func (s *Session) processOutput(m *Manager, conn MessageWriter, data []byte) []byte {
	s.outMu.Lock()
	defer s.outMu.Unlock()

	s.trackAltScreen(data)

	// 剥除备用屏幕切换序列，让全屏程序的输出留在正常回滚缓冲区。
	data = stripAltScreenSeqs(data)

	// 提取并剥离 OSC 7 目录上报序列，避免钩子输出进入终端显示或干扰后续匹配
	var cwdPaths []string
	data, s.oscBuf, cwdPaths = consumeOscCwd(s.oscBuf, data)
	if len(cwdPaths) > 0 {
		if p := cwdPaths[len(cwdPaths)-1]; isValidRemotePath(p) {
			s.setRemoteWD(p)
			m.notifyCWD(s, s.cwdConn(conn), p)
		}
	}

	if s.shellCapActive {
		return s.processShellCapture(data)
	}

	if s.expectPwd {
		conn = s.cwdConn(conn)
		s.scanPWDFromChunk(m, conn, data)
	}

	return data
}

func (s *Session) scanPWDFromChunk(m *Manager, conn MessageWriter, data []byte) {
	conn = s.cwdConn(conn)
	s.outBuf = append(s.outBuf, data...)
	for {
		idx := nextLineBreak(s.outBuf)
		if idx < 0 {
			break
		}
		line := string(s.outBuf[:idx])
		s.outBuf = s.outBuf[idx+1:]

		if p := extractPWDLine(line); p != "" {
			s.finishPWDSync(m, conn, p)
		}
	}
}

func (s *Session) finishPWDSync(m *Manager, conn MessageWriter, path string) {
	s.expectPwd = false
	s.outBuf = nil
	s.setRemoteWD(path)
	m.notifyCWD(s, conn, path)
}

func (s *Session) beginExpectPWD() {
	s.outMu.Lock()
	s.expectPwd = true
	s.outBuf = nil
	s.expectPwdGen++
	gen := s.expectPwdGen
	s.outMu.Unlock()

	// 超时兜底：若迟迟没解析到 pwd 路径（如用户中途又输入其他命令），
	// 关闭监听，避免把后续以 / 开头的输出误判为目录而错误同步。
	time.AfterFunc(3*time.Second, func() {
		s.outMu.Lock()
		defer s.outMu.Unlock()
		if s.expectPwd && s.expectPwdGen == gen {
			s.expectPwd = false
			s.outBuf = nil
		}
	})
}
