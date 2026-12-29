package terminal

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/gorilla/websocket"

	"z-ssh-mygo/backend/internal/settings"
)

var editWatchers sync.Map // key: sessionID|remotePath -> *editWatcher

var (
	errSudoPasswordRequired = errors.New("需要 sudo 密码才能保存")
	errSudoAuthFailed       = errors.New("sudo 密码错误或已过期")
)

// IsSudoPasswordRequired 判断错误是否因 sudo 密码缺失或错误导致
func IsSudoPasswordRequired(err error) bool {
	return errors.Is(err, errSudoPasswordRequired) ||
		errors.Is(err, ErrSudoPasswordRequired) ||
		errors.Is(err, errSudoAuthFailed)
}

// EditOpenInfo 打开编辑器时的远程文件权限信息
type EditOpenInfo struct {
	LocalPath     string `json:"local_path"`
	Writable      bool   `json:"writable"`
	RequiresSudo  bool   `json:"requires_sudo"`
	SudoAvailable bool   `json:"sudo_available"`
	Message       string `json:"message"`
}

type editWatcher struct {
	stop chan struct{}
}

type editFileSnapshot struct {
	size    int64
	modTime time.Time
}

// OpenFileInEditor 下载远程文件并用系统默认编辑器打开，保存后自动上传（必要时通过 sudo 提权）
func (m *Manager) OpenFileInEditor(sessionID, remotePath string) (*EditOpenInfo, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}

	remotePath = normalizeRemotePath(remotePath)
	name := path.Base(remotePath)
	if name == "." || name == "/" || name == "" {
		return nil, fmt.Errorf("无效的文件路径")
	}

	localPath := editLocalFilePath(sessionID, remotePath)
	if err := os.MkdirAll(filepath.Dir(localPath), 0755); err != nil {
		return nil, err
	}

	src, err := sess.SFTP.Open(remotePath)
	if err != nil {
		return nil, fmt.Errorf("打开远程文件失败: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(localPath)
	if err != nil {
		return nil, err
	}
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return nil, err
	}
	dst.Close()

	writable := checkRemoteFileWritable(sess, remotePath)
	sudoAvailable := false
	if !writable {
		sudoAvailable = checkSudoPasswordless(sess)
	}

	if err := openWithConfiguredEditor(localPath); err != nil {
		return nil, err
	}

	m.startEditWatcher(sessionID, remotePath, localPath, sess)

	info := &EditOpenInfo{
		LocalPath:     localPath,
		Writable:      writable,
		RequiresSudo:  !writable,
		SudoAvailable: sudoAvailable,
		Message:       "已在本地编辑器中打开，保存后将自动上传",
	}
	if !writable && sudoAvailable {
		info.Message = "已在本地编辑器中打开；该文件需要 root 权限，保存时将自动使用免密 sudo 提权"
	} else if !writable {
		info.Message = "已在本地编辑器中打开；该文件需要 root 权限，保存时会提示输入 sudo 密码"
	}
	return info, nil
}

func editLocalFilePath(sessionID, remotePath string) string {
	baseName := path.Base(remotePath)
	return filepath.Join(
		os.TempDir(),
		"zlink-edit",
		sessionID,
		editLocalFileName(remotePath, baseName),
	)
}

func editLocalFileName(remotePath, baseName string) string {
	sum := sha256.Sum256([]byte(remotePath))
	return hex.EncodeToString(sum[:4]) + "_" + baseName
}

// SetSudoPassword 缓存 sudo 密码到当前会话内存（不落盘）
func (m *Manager) SetSudoPassword(sessionID, password string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	sess.SetSudoPassword(password)
	return nil
}

// SaveEditFile 立即将本地临时文件保存回远程（用于输入 sudo 密码或手动重试）
func (m *Manager) SaveEditFile(sessionID, remotePath string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}
	remotePath = normalizeRemotePath(remotePath)
	localPath := editLocalFilePath(sessionID, remotePath)
	_, err = m.uploadLocalToRemoteWithRetry(sess, remotePath, localPath, false)
	return err
}

func (s *Session) SetSudoPassword(password string) {
	s.sudoPasswordMu.Lock()
	s.sudoPassword = password
	s.sudoPasswordMu.Unlock()
}

func (s *Session) getSudoPassword() string {
	s.sudoPasswordMu.Lock()
	defer s.sudoPasswordMu.Unlock()
	return s.sudoPassword
}

func (s *Session) clearSudoPassword() {
	s.sudoPasswordMu.Lock()
	s.sudoPassword = ""
	s.sudoPasswordMu.Unlock()
}

// checkRemoteFileWritable 用不截断的 O_WRONLY 探测当前 SSH 用户是否可直接写该文件
func checkRemoteFileWritable(sess *Session, remotePath string) bool {
	info, err := sess.SFTP.Stat(remotePath)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := sess.SFTP.OpenFile(remotePath, os.O_WRONLY)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}

// checkSudoPasswordless 探测是否配置了免密 sudo
func checkSudoPasswordless(sess *Session) bool {
	_, err := sess.RunCommand("sudo -n true")
	return err == nil
}

func openWithConfiguredEditor(path string) error {
	s, err := settings.Get()
	if err != nil {
		s = &settings.Settings{AppTheme: "light"}
	}
	editor := resolveEditorPath(s.DefaultEditor)
	if editor == "" {
		return openWithDefaultApp(path)
	}
	absFile, err := filepath.Abs(path)
	if err != nil {
		absFile = path
	}
	return startEditor(editor, absFile)
}

func resolveEditorPath(editor string) string {
	editor = normalizeEditorPath(editor)
	if editor == "" {
		return ""
	}
	if fileExists(editor) {
		return editor
	}

	if !strings.Contains(editor, `\`) && !strings.Contains(editor, "/") {
		if p, err := exec.LookPath(editor); err == nil && fileExists(p) {
			return p
		}
		if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(editor), ".exe") {
			if p, err := exec.LookPath(editor + ".exe"); err == nil && fileExists(p) {
				return p
			}
		}
	}

	if runtime.GOOS != "windows" {
		return editor
	}

	localApp := os.Getenv("LOCALAPPDATA")
	var bases []string
	if localApp != "" {
		bases = append(bases, filepath.Join(localApp, "Programs", "Microsoft VS Code"))
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		bases = append(bases, filepath.Join(pf, "Microsoft VS Code"))
	}
	if pf86 := os.Getenv("ProgramFiles(x86)"); pf86 != "" {
		bases = append(bases, filepath.Join(pf86, "Microsoft VS Code"))
	}

	isCodeLike := strings.EqualFold(editor, "code") ||
		strings.EqualFold(editor, "code.exe") ||
		strings.EqualFold(editor, "Code.exe")
	var candidates []string
	if isCodeLike {
		candidates = []string{
			filepath.Join("bin", "code.cmd"),
			"Code.exe",
			"code.cmd",
			editor,
		}
	} else if !strings.Contains(editor, `\`) && !strings.Contains(editor, "/") {
		candidates = []string{editor, editor + ".exe"}
	}
	for _, name := range candidates {
		for _, base := range bases {
			p := filepath.Join(base, name)
			if fileExists(p) {
				return p
			}
		}
	}
	return editor
}

func normalizeEditorPath(editor string) string {
	editor = strings.TrimSpace(editor)
	editor = strings.Trim(editor, `"'`)
	if editor == "" {
		return ""
	}
	if runtime.GOOS == "windows" {
		editor = filepath.Clean(strings.ReplaceAll(editor, "/", `\`))
	}
	return editor
}

func startEditor(editor, filePath string) error {
	if _, err := os.Stat(filePath); err != nil {
		return fmt.Errorf("临时文件不存在: %w", err)
	}

	if !fileExists(editor) {
		if !strings.Contains(editor, `\`) && !strings.Contains(editor, "/") {
			return fmt.Errorf("编辑器路径无效（仅保存了文件名 %s），请在偏好设置中用「浏览」重新选择 Code.exe", editor)
		}
		return fmt.Errorf("编辑器不存在: %s", editor)
	}

	cmd := buildEditorCommand(editor, filePath)
	log.Printf("启动编辑器: %v", cmd.Args)
	if err := cmd.Start(); err != nil {
		if runtime.GOOS == "windows" {
			if err2 := startEditorDetached(editor, filePath); err2 == nil {
				return nil
			}
		}
		return fmt.Errorf("启动编辑器失败 (%s): %w", editor, err)
	}
	return nil
}

func startEditorDetached(editor, filePath string) error {
	cmd := exec.Command("cmd", "/c", "start", "", editor, filePath)
	configureWindowsProcess(cmd)
	return cmd.Start()
}

func buildEditorCommand(editor, filePath string) *exec.Cmd {
	if runtime.GOOS != "windows" {
		return exec.Command(editor, filePath)
	}

	ext := strings.ToLower(filepath.Ext(editor))
	switch ext {
	case ".cmd", ".bat":
		cmd := exec.Command("cmd", "/c", editor, filePath)
		configureWindowsProcess(cmd)
		return cmd
	default:
		// GUI 程序（如 Code.exe）不要 HideWindow，否则可能无法显示或间歇性启动失败
		return exec.Command(editor, filePath)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func openWithDefaultApp(path string) error {
	switch runtime.GOOS {
	case "windows":
		cmd := exec.Command("cmd", "/c", "start", "", path)
		configureWindowsProcess(cmd)
		return cmd.Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}

func (m *Manager) startEditWatcher(sessionID, remotePath, localPath string, sess *Session) {
	key := sessionID + "|" + remotePath
	if old, ok := editWatchers.Load(key); ok {
		if w, _ := old.(*editWatcher); w != nil {
			close(w.stop)
		}
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return
	}

	_ = watcher.Add(localPath)
	_ = watcher.Add(filepath.Dir(localPath))

	ew := &editWatcher{stop: make(chan struct{})}
	editWatchers.Store(key, ew)

	go func() {
		defer watcher.Close()
		defer func() {
			if current, ok := editWatchers.Load(key); ok && current == ew {
				editWatchers.Delete(key)
			}
		}()

		var debounce *time.Timer
		var uploadMu sync.Mutex
		lastUploaded, _ := snapshotLocalFile(localPath)

		upload := func() {
			uploadMu.Lock()
			defer uploadMu.Unlock()

			snap, err := waitForStableLocalFile(localPath)
			if err != nil {
				log.Printf("自动上传失败，读取本地文件状态失败: %v", err)
				return
			}
			if snap == lastUploaded {
				return
			}

			if _, err := m.uploadLocalToRemoteWithRetry(sess, remotePath, localPath, true); err != nil {
				log.Printf("自动上传失败: %v", err)
				return
			}

			lastUploaded = snap
			if sess.WebSocket != nil {
				m.notifyCWD(sess, sess.WebSocket, sess.getRemoteWD())
			}
		}

		scheduleUpload := func() {
			if debounce != nil {
				debounce.Stop()
			}
			debounce = time.AfterFunc(800*time.Millisecond, upload)
		}

		for {
			select {
			case <-ew.stop:
				if debounce != nil {
					debounce.Stop()
				}
				return
			case event, ok := <-watcher.Events:
				if !ok {
					return
				}
				if event.Op&(fsnotify.Write|fsnotify.Create|fsnotify.Rename) != 0 {
					if isEditFileEvent(event.Name, localPath) {
						_ = watcher.Add(localPath)
						scheduleUpload()
					}
				}
			case <-watcher.Errors:
			}
		}
	}()
}

func isEditFileEvent(eventPath, localPath string) bool {
	eventPath = filepath.Clean(eventPath)
	localPath = filepath.Clean(localPath)
	if eventPath == localPath {
		return true
	}
	return filepath.Clean(filepath.Dir(eventPath)) == filepath.Clean(filepath.Dir(localPath))
}

func snapshotLocalFile(localPath string) (editFileSnapshot, error) {
	stat, err := os.Stat(localPath)
	if err != nil {
		return editFileSnapshot{}, err
	}
	return editFileSnapshot{
		size:    stat.Size(),
		modTime: stat.ModTime(),
	}, nil
}

func waitForStableLocalFile(localPath string) (editFileSnapshot, error) {
	var prev editFileSnapshot
	for i := 0; i < 8; i++ {
		cur, err := snapshotLocalFile(localPath)
		if err != nil {
			time.Sleep(150 * time.Millisecond)
			continue
		}
		if i > 0 && cur == prev {
			return cur, nil
		}
		prev = cur
		time.Sleep(150 * time.Millisecond)
	}
	if prev == (editFileSnapshot{}) {
		return prev, fmt.Errorf("临时文件不可用: %s", localPath)
	}
	return prev, nil
}

func (m *Manager) uploadLocalToRemoteWithRetry(sess *Session, remotePath, localPath string, notify bool) (bool, error) {
	var lastErr error
	var sudoUsed bool
	for i := 0; i < 4; i++ {
		if i > 0 {
			time.Sleep(time.Duration(i) * 250 * time.Millisecond)
		}
		used, err := m.uploadLocalToRemote(sess, remotePath, localPath)
		sudoUsed, lastErr = used, err
		if err == nil {
			break
		}
		// 权限类错误重试无意义，直接上报
		if IsSudoPasswordRequired(err) || isPermissionError(err) {
			break
		}
	}
	if notify {
		notifyEditUploadResult(sess, remotePath, sudoUsed, lastErr)
	}
	return sudoUsed, lastErr
}

func (m *Manager) uploadLocalToRemote(sess *Session, remotePath, localPath string) (bool, error) {
	src, err := os.Open(localPath)
	if err != nil {
		return false, err
	}
	defer src.Close()

	dst, err := sess.SFTP.Create(remotePath)
	if err == nil {
		_, copyErr := copySFTP(dst, src)
		closeErr := dst.Close()
		if copyErr == nil && closeErr == nil {
			return false, nil
		}
		if copyErr != nil {
			err = copyErr
		} else {
			err = closeErr
		}
	}
	if !isPermissionError(err) {
		return false, err
	}
	return true, m.uploadLocalToRemoteWithSudo(sess, remotePath, localPath)
}

// uploadLocalToRemoteWithSudo 将新内容先上传到用户可写的临时文件，再经 sudo 原子替换目标文件
func (m *Manager) uploadLocalToRemoteWithSudo(sess *Session, remotePath, localPath string) error {
	uid, gid, mode := remoteFileOwnerAndMode(sess, remotePath)

	tmpPath, err := uploadEditTempFile(sess, localPath)
	if err != nil {
		return fmt.Errorf("上传临时文件失败: %w", err)
	}
	defer func() {
		_ = sess.SFTP.Remove(tmpPath)
	}()

	installCmd := fmt.Sprintf(
		"install -o %s -g %s -m %s %s %s",
		uid, gid, mode, shellQuote(tmpPath), shellQuote(remotePath),
	)
	_, err = runElevated(sess, installCmd)
	if err != nil {
		if errors.Is(err, errSudoPasswordRequired) {
			return errSudoPasswordRequired
		}
		return fmt.Errorf("sudo 保存失败: %w", err)
	}
	return nil
}

func runCommandWithStdin(sess *Session, cmd, stdin string) (string, error) {
	sshSess, err := sess.Conn.NewSession()
	if err != nil {
		return "", err
	}
	defer sshSess.Close()
	sshSess.Stdin = strings.NewReader(stdin)
	out, err := sshSess.CombinedOutput(cmd)
	return string(out), err
}

// remoteFileOwnerAndMode 读取远程文件属主与权限，用于在 sudo 替换后保持一致
func remoteFileOwnerAndMode(sess *Session, remotePath string) (uid, gid, mode string) {
	uid, gid, mode = "0", "0", "644"
	cmds := []string{
		fmt.Sprintf("stat -c '%%u %%g %%a' %s", shellQuote(remotePath)),
		fmt.Sprintf("stat -f '%%u %%g %%Lp' %s", shellQuote(remotePath)),
	}
	for _, cmd := range cmds {
		out, err := sess.RunCommand(cmd)
		if err != nil {
			continue
		}
		if u, g, m, ok := parseRemoteStatOutput(out); ok {
			return u, g, m
		}
	}
	return uid, gid, mode
}

func parseRemoteStatOutput(out string) (uid, gid, mode string, ok bool) {
	fields := strings.Fields(out)
	if len(fields) < 3 || !allDigits(fields[0]) || !allDigits(fields[1]) || !allDigits(fields[2]) {
		return "", "", "", false
	}
	return fields[0], fields[1], fields[2], true
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func uploadEditTempFile(sess *Session, localPath string) (string, error) {
	var randBytes [8]byte
	if _, err := rand.Read(randBytes[:]); err != nil {
		return "", err
	}
	name := fmt.Sprintf("zlink-edit-%d-%s", os.Getpid(), hex.EncodeToString(randBytes[:]))
	dirs := []string{"/tmp"}
	if sess.HomeWD != "" && sess.HomeWD != "/tmp" {
		dirs = append(dirs, sess.HomeWD)
	}
	var lastErr error
	for _, dir := range dirs {
		tmpPath := path.Join(dir, name)
		src, err := os.Open(localPath)
		if err != nil {
			return "", err
		}
		dst, err := sess.SFTP.Create(tmpPath)
		if err != nil {
			src.Close()
			lastErr = err
			continue
		}
		_, copyErr := copySFTP(dst, src)
		closeErr := dst.Close()
		src.Close()
		if copyErr == nil && closeErr == nil {
			return tmpPath, nil
		}
		_ = sess.SFTP.Remove(tmpPath)
		if copyErr != nil {
			lastErr = copyErr
		} else {
			lastErr = closeErr
		}
	}
	return "", lastErr
}

func isPermissionError(err error) bool {
	if err == nil {
		return false
	}
	return isAuthOrPermissionError(err.Error())
}

func notifyEditUploadResult(sess *Session, remotePath string, sudoUsed bool, uploadErr error) {
	if sess.WebSocket == nil {
		return
	}
	payload := map[string]interface{}{
		"path": remotePath,
	}
	if uploadErr == nil {
		payload["type"] = "edit_upload_saved"
		payload["via_sudo"] = sudoUsed
		payload["message"] = "已通过 sudo 保存到远程"
	} else {
		payload["type"] = "edit_upload_failed"
		switch {
		case errors.Is(uploadErr, errSudoAuthFailed):
			payload["reason"] = "sudo_password_required"
			payload["message"] = "sudo 密码错误，请重新输入"
		case IsSudoPasswordRequired(uploadErr):
			payload["reason"] = "sudo_password_required"
			payload["message"] = "保存需要 root 权限，请输入 sudo 密码"
		case isPermissionError(uploadErr):
			payload["reason"] = "permission_denied"
			payload["message"] = "保存失败：权限不足，无法写入该文件（可输入 sudo 密码提权或改用 root 账号连接）"
		default:
			payload["reason"] = "other"
			payload["message"] = "保存失败: " + uploadErr.Error()
		}
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	_ = sess.wsWrite(websocket.TextMessage, data)
}

func (m *Manager) stopEditWatchers(sessionID string) {
	prefix := sessionID + "|"
	editWatchers.Range(func(key, value interface{}) bool {
		if k, ok := key.(string); ok && len(k) > len(prefix) && k[:len(prefix)] == prefix {
			if w, _ := value.(*editWatcher); w != nil {
				close(w.stop)
			}
			editWatchers.Delete(key)
		}
		return true
	})
}
