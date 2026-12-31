package terminal

import (
	"golang.org/x/crypto/ssh"
	"io"
	"strings"
	"sync"
)

// nativeStream 将 SSH 会话的 stdin/stdout/stderr 包装为 io.ReadWriteCloser，
// 供纯 Go 原生 UI 终端直接读写 PTY（无 WebSocket、无 WebView）。
type nativeStream struct {
	mgr     *Manager
	sess    *Session
	pending []byte
	output  *io.PipeReader
}

// NativeStream 返回已建立会话的原生双向流。Read 返回已过滤 OSC/CWD 控制序列、
// 可直接送入 ANSI 终端渲染器的输出；Write 写入远程 shell 并同步跟踪目录。
func (m *Manager) NativeStream(sessionID string) (io.ReadWriteCloser, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}
	// SSH 服务器可以独立发送标准错误。两条流都需要持续读取，否则通道窗口会耗尽。
	r, w := io.Pipe()
	var readers sync.WaitGroup
	for _, src := range []io.Reader{sess.Stdout, sess.Stderr} {
		if src != nil {
			readers.Go(func() { _, _ = io.Copy(w, src) })
		}
	}
	go func() {
		readers.Wait()
		err := sess.Session.Wait()
		if _, missing := err.(*ssh.ExitMissingError); missing {
			_ = w.CloseWithError(err)
		} else {
			_ = w.Close()
		}
	}()
	return &nativeStream{mgr: m, sess: sess, output: r}, nil
}

func (s *nativeStream) Read(p []byte) (int, error) {
	if len(s.pending) > 0 {
		n := copy(p, s.pending)
		s.pending = s.pending[n:]
		return n, nil
	}
	n, err := s.output.Read(p)
	if n > 0 {
		forward := s.sess.processOutput(s.mgr, nil, p[:n])
		size := copy(p, forward)
		if size < len(forward) {
			s.pending = append([]byte(nil), forward[size:]...)
		}
		return size, nil
	}
	return 0, err
}

func (s *nativeStream) Write(p []byte) (int, error) {
	chunk := string(p)
	s.mgr.recordNativeInput(s.sess, chunk)
	s.sess.stdinMu.Lock()
	defer s.sess.stdinMu.Unlock()
	if err := writeAll(s.sess.Stdin, p); err != nil {
		return 0, err
	}
	return len(p), nil
}

func (s *nativeStream) Close() error {
	_ = s.output.Close()
	s.mgr.removeSession(s.sess.ID)
	return nil
}

// recordNativeInput 与 WebSocket 的 'i' 分支保持一致的目录跟踪逻辑。
func (m *Manager) recordNativeInput(sess *Session, chunk string) {
	sess.mu.Lock()
	defer sess.mu.Unlock()
	sess.inputBuf.WriteString(chunk)
	combined := sess.inputBuf.String()
	if strings.ContainsAny(combined, "\n\r") {
		m.handleInputSync(sess, nil, combined)
		sess.inputBuf.Reset()
	} else if !isEditingCDInput(combined) {
		sess.bumpPWDSyncGen()
	}
}

// SendNativeInput 向原生终端会话写入用户输入。
func (m *Manager) SendNativeInput(sessionID, chunk string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	m.recordNativeInput(sess, chunk)
	sess.stdinMu.Lock()
	defer sess.stdinMu.Unlock()
	return writeAll(sess.Stdin, []byte(chunk))
}

// ResizeNative 通知远程 PTY 终端尺寸变化。
func (m *Manager) ResizeNative(sessionID string, rows, cols int) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	if rows < 1 {
		rows = 24
	}
	if cols < 1 {
		cols = 80
	}
	return sess.Session.WindowChange(rows, cols)
}
