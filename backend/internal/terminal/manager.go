package terminal

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"z-ssh-mygo/backend/internal/models"
	"z-ssh-mygo/backend/internal/server"
	"z-ssh-mygo/backend/internal/sshauth"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

// MessageWriter 是终端输出通道的最小接口：WebSocket 与原生 UI 回调均可实现。
type MessageWriter interface {
	WriteMessage(messageType int, data []byte) error
}

// Session SSH 终端会话
type Session struct {
	ID               string
	ServerID         int64
	ServerUser       string
	ServerHost       string
	ServerPort       int
	ServerAuthMethod string
	Conn             *ssh.Client
	SFTP             *sftp.Client
	Session          *ssh.Session
	Stdin            io.WriteCloser
	Stdout           io.Reader
	Stderr           io.Reader
	WebSocket        MessageWriter
	RemoteWD         string
	HomeWD           string
	inputBuf         strings.Builder
	outBuf           []byte
	expectPwd        bool
	altScreen        bool
	mu               sync.Mutex
	outMu            sync.Mutex
	wdMu             sync.RWMutex
	wsWriteMu        sync.Mutex
	stdinMu          sync.Mutex
	oscBuf           []byte
	lastCWDNotify    string
	lastCWDNotifyAt  time.Time
	pwdSyncGen       uint64
	expectPwdGen     uint64
	shellCapActive   bool
	shellCapSuppress bool
	shellCapCollect  bool
	shellCapBegin    string
	shellCapEnd      string
	shellCapBuf      []byte
	shellCapOut      strings.Builder
	shellCapResult   chan shellCaptureResult
	shellCapGen      uint64
	keepaliveStop    chan struct{}
	sudoPasswordMu   sync.Mutex
	sudoPassword     string
}

func (s *Session) wsWrite(msgType int, data []byte) error {
	return s.wsWriteTo(nil, msgType, data)
}

// wsWriteTo 在互斥锁保护下向指定连接写入消息（conn 为空时写当前 WebSocket），避免多 goroutine 并发写同一连接。
func (s *Session) wsWriteTo(conn MessageWriter, msgType int, data []byte) error {
	s.wsWriteMu.Lock()
	defer s.wsWriteMu.Unlock()
	if conn == nil {
		conn = s.WebSocket
	}
	if conn == nil {
		return nil
	}
	return conn.WriteMessage(msgType, data)
}

func (s *Session) getWebSocket() MessageWriter {
	s.wsWriteMu.Lock()
	defer s.wsWriteMu.Unlock()
	return s.WebSocket
}

func (s *Session) setWebSocket(conn MessageWriter) {
	s.wsWriteMu.Lock()
	defer s.wsWriteMu.Unlock()
	s.WebSocket = conn
}

// Manager SSH 连接管理器
type Manager struct {
	ConfirmHost  func(address, previous, current string) bool
	sessions     map[string]*Session
	mu           sync.RWMutex
	composeCache map[string]composeCacheEntry
	composeMu    sync.RWMutex
}

// NewManager 创建 SSH 终端管理器
func NewManager() *Manager {
	return &Manager{
		sessions:     make(map[string]*Session),
		composeCache: make(map[string]composeCacheEntry),
	}
}

type composeCacheEntry struct {
	files     []DockerComposeFile
	expiresAt time.Time
}

func (m *Manager) getComposeCache(key string) ([]DockerComposeFile, bool) {
	m.composeMu.RLock()
	defer m.composeMu.RUnlock()
	entry, ok := m.composeCache[key]
	if !ok || time.Now().After(entry.expiresAt) {
		return nil, false
	}
	return entry.files, true
}

func (m *Manager) setComposeCache(key string, files []DockerComposeFile) {
	m.composeMu.Lock()
	defer m.composeMu.Unlock()
	if m.composeCache == nil {
		m.composeCache = make(map[string]composeCacheEntry)
	}
	m.composeCache[key] = composeCacheEntry{
		files:     files,
		expiresAt: time.Now().Add(composeCacheTTL),
	}
}

func (m *Manager) clearComposeCache(sessionID string) {
	m.composeMu.Lock()
	defer m.composeMu.Unlock()
	prefix := sessionID + "|"
	for key := range m.composeCache {
		if strings.HasPrefix(key, prefix) {
			delete(m.composeCache, key)
		}
	}
}

func (m *Manager) getSession(sessionID string) (*Session, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	sess, ok := m.sessions[sessionID]
	if !ok || sess == nil {
		return nil, fmt.Errorf("会话不存在或已断开")
	}
	return sess, nil
}

func (m *Manager) createSession(sessionID string, srv models.Server) (*Session, error) {
	authMethods, err := sshauth.AuthMethods(srv)
	if err != nil {
		return nil, err
	}
	config := &ssh.ClientConfig{
		User:            srv.Username,
		Auth:            authMethods,
		HostKeyCallback: m.checkHostKey,
		Timeout:         10 * time.Second,
	}

	addr := fmt.Sprintf("%s:%d", srv.Host, srv.Port)
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, fmt.Errorf("SSH连接失败: %v", err)
	}

	sftpClient, err := sftp.NewClient(client, sftp.UseConcurrentWrites(true))
	if err != nil {
		client.Close()
		return nil, fmt.Errorf("SFTP初始化失败: %v", err)
	}

	homeWD := resolveRemoteHome(sftpClient, client)

	session, err := client.NewSession()
	if err != nil {
		sftpClient.Close()
		client.Close()
		return nil, fmt.Errorf("创建会话失败: %v", err)
	}

	modes := ssh.TerminalModes{
		// 初始关闭回显，避免写入的目录同步钩子脚本在启动时回显到屏幕（脚本末尾 stty echo 恢复）
		ssh.ECHO:          0,
		ssh.TTY_OP_ISPEED: 14400,
		ssh.TTY_OP_OSPEED: 14400,
	}

	if err := session.RequestPty("xterm-256color", 24, 80, modes); err != nil {
		session.Close()
		sftpClient.Close()
		client.Close()
		return nil, fmt.Errorf("请求PTY失败: %v", err)
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		session.Close()
		sftpClient.Close()
		client.Close()
		return nil, err
	}

	stdout, err := session.StdoutPipe()
	if err != nil {
		session.Close()
		sftpClient.Close()
		client.Close()
		return nil, err
	}

	stderr, err := session.StderrPipe()
	if err != nil {
		session.Close()
		sftpClient.Close()
		client.Close()
		return nil, err
	}

	if err := session.Shell(); err != nil {
		session.Close()
		sftpClient.Close()
		client.Close()
		return nil, fmt.Errorf("启动Shell失败: %v", err)
	}

	// 在把会话放入会话表供用户输入前，同步把目录钩子写入 PTY（首个被 shell 读取的命令，不经过 Ctrl+C）
	if err := writeShellCwdHook(stdin); err != nil {
		log.Printf("写入目录同步钩子失败: %v", err)
	}

	authMethod := srv.AuthMethod
	if authMethod == "" {
		authMethod = "password"
	}
	sess := &Session{
		ID:               sessionID,
		ServerID:         srv.ID,
		ServerUser:       srv.Username,
		ServerHost:       srv.Host,
		ServerPort:       srv.Port,
		ServerAuthMethod: authMethod,
		Conn:             client,
		SFTP:             sftpClient,
		Session:          session,
		Stdin:            stdin,
		Stdout:           stdout,
		Stderr:           stderr,
		keepaliveStop:    make(chan struct{}),
	}
	startSSHKeepalive(client, sess.keepaliveStop)

	sess.HomeWD = homeWD
	sess.setRemoteWD(homeWD)

	m.mu.Lock()
	m.sessions[sessionID] = sess
	m.mu.Unlock()

	return sess, nil
}

func (m *Manager) removeSession(sessionID string) {
	m.stopEditWatchers(sessionID)
	m.clearComposeCache(sessionID)

	m.mu.Lock()
	defer m.mu.Unlock()

	if sess, ok := m.sessions[sessionID]; ok {
		sess.clearSudoPassword()
		if sess.keepaliveStop != nil {
			close(sess.keepaliveStop)
			sess.keepaliveStop = nil
		}
		sess.Session.Close()
		if sess.SFTP != nil {
			sess.SFTP.Close()
		}
		sess.Conn.Close()
		delete(m.sessions, sessionID)
	}
}

func (m *Manager) handleInputSync(sess *Session, conn MessageWriter, chunk string) {
	edited := applyTerminalLineEditing(chunk)
	cmd, arg := parseLastCommandFromEdited(edited)
	switch cmd {
	case "pwd":
		// 用户手动输入了 pwd：不注入任何命令，仅监听其输出来同步右侧目录。
		sess.beginExpectPWD()
	case "cd":
		sess.bumpPWDSyncGen()
		// 仅对可静态确定的纯文本路径做即时 SFTP 预同步（不写终端 stdin）；
		// 含 Tab 补全、变量、空格或 cd - 等情况由 shell 提示符钩子通过 OSC 7 上报真实 cwd。
		target := resolveCD(sess.getRemoteWD(), sess.HomeWD, arg)
		if cdInputNeedsPWDSync(chunk, arg, target) {
			return
		}
		if m.tryNotifyDir(sess, conn, target) {
			return
		}
		if canResolveCDStatically(arg) && isValidRemotePath(target) {
			m.notifyCDResolved(sess, conn, target)
		}
	default:
		sess.bumpPWDSyncGen()
	}
}

func (m *Manager) notifyCDResolved(sess *Session, conn MessageWriter, dir string) {
	dir = normalizeRemotePath(dir)
	sess.setRemoteWD(dir)
	m.notifyCWD(sess, conn, dir)
}

func (sess *Session) bumpPWDSyncGen() {
	sess.wdMu.Lock()
	sess.pwdSyncGen++
	sess.wdMu.Unlock()
}

func (m *Manager) tryNotifyDir(sess *Session, conn MessageWriter, dir string) bool {
	dir = normalizeRemotePath(dir)
	if _, err := sess.SFTP.Stat(dir); err != nil {
		return false
	}
	sess.setRemoteWD(dir)
	m.notifyCWD(sess, conn, dir)
	return true
}

// RequestPWDFromShell 推送当前已跟踪的远程目录，不再向交互式 shell 注入 pwd 命令。
func (m *Manager) RequestPWDFromShell(sessionID string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	m.notifyCWD(sess, sess.getWebSocket(), sess.getRemoteWD())
	return nil
}

func (m *Manager) notifyCWD(sess *Session, conn MessageWriter, wd string) {
	if sess == nil {
		return
	}
	if conn == nil {
		conn = sess.getWebSocket()
	}
	if conn == nil {
		return
	}
	wd = normalizeRemotePath(wd)
	if !isValidRemotePath(wd) {
		return
	}
	sess.wdMu.Lock()
	if wd == sess.lastCWDNotify && time.Since(sess.lastCWDNotifyAt) < 400*time.Millisecond {
		sess.wdMu.Unlock()
		return
	}
	sess.lastCWDNotify = wd
	sess.lastCWDNotifyAt = time.Now()
	sess.wdMu.Unlock()

	payload, err := json.Marshal(map[string]string{
		"type": "cwd",
		"path": wd,
	})
	if err != nil {
		return
	}
	sess.wsWriteTo(conn, websocket.TextMessage, payload)
}

// PrepareSessionFromServer 用已查到的服务器信息建立会话，避免重复查库
func (m *Manager) PrepareSessionFromServer(sessionID string, srv models.Server) error {
	m.mu.RLock()
	if _, ok := m.sessions[sessionID]; ok {
		m.mu.RUnlock()
		return nil
	}
	m.mu.RUnlock()

	_, err := m.createSession(sessionID, srv)
	return err
}

// PrepareSession 在 WebSocket 连接前建立 SSH/SFTP 会话，供文件 API 与终端共用
func (m *Manager) PrepareSession(sessionID string, serverID int64) error {
	srv, err := server.GetSSHByID(serverID)
	if err != nil {
		return err
	}
	return m.PrepareSessionFromServer(sessionID, srv)
}

// GetSessionHomePath 返回会话的用户主目录
func (m *Manager) GetSessionHomePath(sessionID string) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	if sess.HomeWD != "" {
		return sess.HomeWD, nil
	}
	return sess.getRemoteWD(), nil
}

// RefreshRemoteWD 推送当前跟踪的远程工作目录
func (m *Manager) RefreshRemoteWD(sessionID string) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	wd := sess.getRemoteWD()
	if ws := sess.getWebSocket(); ws != nil {
		m.notifyCWD(sess, ws, wd)
	}
	return wd, nil
}

func splitPayload(data []byte) [][]byte {
	for i, b := range data {
		if b == ',' {
			return [][]byte{data[:i], data[i+1:]}
		}
	}
	return nil
}

func wsError(conn MessageWriter, msg string) {
	_ = conn.WriteMessage(websocket.TextMessage, []byte("\x1b[31m错误: "+msg+"\x1b[0m\r\n"))
}

func writeAll(w io.Writer, data []byte) error {
	for len(data) > 0 {
		n, err := w.Write(data)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		data = data[n:]
	}
	return nil
}

// HandleWebSocket 处理 SSH 终端 WebSocket
func (m *Manager) HandleWebSocket(w http.ResponseWriter, r *http.Request) {
	sessionID := r.URL.Query().Get("session_id")
	serverIDStr := r.URL.Query().Get("server_id")
	serverID, _ := strconv.ParseInt(serverIDStr, 10, 64)

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("WebSocket升级失败: %v", err)
		return
	}
	defer conn.Close()

	if sessionID == "" {
		wsError(conn, "session_id 不能为空")
		return
	}

	sess, err := m.getSession(sessionID)
	if err != nil {
		if serverID <= 0 {
			wsError(conn, "会话不存在或已过期，请重新连接")
			return
		}
		var srv models.Server
		srv, err = server.GetSSHByID(serverID)
		if err != nil {
			msg := "服务器不存在"
			if !errors.Is(err, server.ErrNotFound) {
				msg = "服务暂时不可用，请重试"
			}
			wsError(conn, msg)
			return
		}
		sess, err = m.createSession(sessionID, srv)
		if err != nil {
			wsError(conn, err.Error())
			return
		}
	} else if serverID > 0 && serverID != sess.ServerID {
		wsError(conn, "会话与服务器不匹配")
		return
	}
	defer m.removeSession(sessionID)

	sess.setWebSocket(conn)

	sess.wsWriteTo(conn, websocket.TextMessage, []byte(fmt.Sprintf(
		"\x1b[32m已连接到 %s@%s:%d\x1b[0m\r\n",
		sess.ServerUser, sess.ServerHost, sess.ServerPort,
	)))

	wsStop := make(chan struct{})
	defer close(wsStop)
	startWebSocketKeepalive(conn, wsStop)

	// 文件面板以主目录为准，不跟 shell 启动后可能被 profile 改掉的 cwd
	m.tryNotifyDir(sess, conn, sess.HomeWD)

	go m.pumpStream(sess, conn, sess.Stdout)
	go m.pumpStream(sess, conn, sess.Stderr)

	go func() {
		waitErr := sess.Session.Wait()
		if waitErr != nil {
			log.Printf("SSH 会话结束: %v", waitErr)
		}
		// 通知前端：shell 正常退出，勿自动重连
		_ = sess.wsWriteTo(conn, websocket.TextMessage, []byte(`{"type":"session_end","reason":"shell_exit"}`))
		_ = conn.WriteControl(
			websocket.CloseMessage,
			websocket.FormatCloseMessage(websocket.CloseNormalClosure, "shell_exit"),
			time.Now().Add(2*time.Second),
		)
		conn.Close()
	}()

	for {
		_ = conn.SetReadDeadline(time.Now().Add(wsPongWait))
		_, message, err := conn.ReadMessage()
		if err != nil {
			break
		}
		if len(message) == 0 {
			continue
		}

		msgType := message[0]
		payload := message[1:]

		switch msgType {
		case 'i':
			sess.mu.Lock()
			sess.inputBuf.Write(payload)
			chunk := sess.inputBuf.String()
			shouldSync := strings.Contains(chunk, "\n") || strings.Contains(chunk, "\r")
			if shouldSync {
				m.handleInputSync(sess, conn, chunk)
				sess.inputBuf.Reset()
			} else {
				// 编辑 cd 行（退格/方向键等）时取消旧 pwd 任务，但不影响随后回车触发的 pwd。
				if !isEditingCDInput(sess.inputBuf.String()) {
					sess.bumpPWDSyncGen()
				}
			}
			sess.mu.Unlock()
			sess.stdinMu.Lock()
			writeErr := writeAll(sess.Stdin, payload)
			sess.stdinMu.Unlock()
			if writeErr != nil {
				log.Printf("写入stdin失败: %v", writeErr)
			}
		case 'r':
			parts := splitPayload(payload)
			if len(parts) == 2 {
				rows, _ := strconv.Atoi(string(parts[0]))
				cols, _ := strconv.Atoi(string(parts[1]))
				sess.Session.WindowChange(rows, cols)
			}
		}
	}
}

func (m *Manager) pumpStream(sess *Session, conn MessageWriter, r io.Reader) {
	buf := make([]byte, 4096)
	for {
		n, err := r.Read(buf)
		if err != nil {
			break
		}
		chunk := buf[:n]
		forward := sess.processOutput(m, conn, chunk)
		if len(forward) > 0 {
			sess.wsWriteTo(conn, websocket.BinaryMessage, forward)
		}
	}
}

// NewSessionID 生成终端会话 ID
func NewSessionID(serverID int64) string {
	return fmt.Sprintf("ssh_%d_%d", serverID, time.Now().UnixNano())
}

// GetSession 获取指定 ID 的会话
func (m *Manager) GetSession(sessionID string) (*Session, error) {
	return m.getSession(sessionID)
}

// RunCommand 在远程服务器上执行命令并返回输出
func (s *Session) RunCommand(cmd string) (string, error) {
	session, err := s.Conn.NewSession()
	if err != nil {
		return "", fmt.Errorf("创建会话失败: %v", err)
	}
	defer session.Close()

	output, err := session.CombinedOutput(cmd)
	if err != nil {
		return string(output), fmt.Errorf("执行命令失败: %v", err)
	}
	return string(output), nil
}
