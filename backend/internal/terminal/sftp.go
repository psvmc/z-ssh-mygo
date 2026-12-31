package terminal

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"z-ssh-mygo/backend/internal/settings"
)

// FileEntry 远程文件项
type FileEntry struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	IsDir       bool   `json:"is_dir"`
	IsSymlink   bool   `json:"is_symlink"`
	LinkTarget  string `json:"link_target,omitempty"`
	ResolvePath string `json:"resolve_path,omitempty"` // 符号链接解析后的路径，供展示目标等场景使用
	Size        int64  `json:"size"`
	Mode        string `json:"mode"`
	ModTime     string `json:"mod_time"`
}

func normalizeRemotePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return path.Clean(p)
}

func resolveRemoteSymlink(baseDir, target string) string {
	target = strings.TrimSpace(target)
	if target == "" {
		return ""
	}
	if path.IsAbs(target) {
		return normalizeRemotePath(target)
	}
	return normalizeRemotePath(path.Join(baseDir, target))
}

func fileEntryFromSFTP(sftpClient *sftp.Client, dir string, e os.FileInfo) FileEntry {
	entryPath := path.Join(dir, e.Name())
	fe := FileEntry{
		Name:    e.Name(),
		Path:    entryPath,
		IsDir:   e.IsDir(),
		Size:    e.Size(),
		Mode:    e.Mode().String(),
		ModTime: e.ModTime().Format(time.RFC3339),
	}
	if e.Mode()&os.ModeSymlink == 0 {
		return fe
	}
	fe.IsSymlink = true
	target, err := sftpClient.ReadLink(entryPath)
	if err != nil {
		return fe
	}
	fe.LinkTarget = target
	resolved := resolveRemoteSymlink(dir, target)
	fe.ResolvePath = resolved
	if info, err := sftpClient.Stat(resolved); err == nil {
		fe.IsDir = info.IsDir()
		if fe.IsDir {
			fe.Size = 0
		} else {
			fe.Size = info.Size()
		}
	}
	return fe
}

func absCleanRemotePath(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + strings.TrimPrefix(p, "/")
	}
	return path.Clean(p)
}

// resolveRemoteHome 解析登录用户主目录（SFTP / passwd，避免 shell $HOME 相对路径问题）
func resolveRemoteHome(sftpClient *sftp.Client, conn *ssh.Client) string {
	try := func(p string) string {
		p = absCleanRemotePath(p)
		if p == "" || p == "/" {
			return ""
		}
		if _, err := sftpClient.Stat(p); err != nil {
			return ""
		}
		return p
	}

	if sftpClient != nil {
		if wd, err := sftpClient.Getwd(); err == nil {
			if p := try(wd); p != "" {
				return p
			}
		}
		if wd, err := sftpClient.RealPath("."); err == nil {
			if p := try(wd); p != "" {
				return p
			}
		}
	}

	if conn != nil {
		session, err := conn.NewSession()
		if err == nil {
			defer session.Close()
			out, err := session.Output(`getent passwd "$(id -un 2>/dev/null || echo $USER)" 2>/dev/null | head -1 | cut -d: -f6`)
			if err == nil {
				if p := try(string(out)); p != "" {
					return p
				}
			}
			out, err = session.Output(`sh -c 'cd ~ && pwd -P 2>/dev/null || cd ~ && pwd'`)
			if err == nil {
				if p := try(string(out)); p != "" {
					return p
				}
			}
		}
	}

	return "/"
}

// ListDir 列出远程目录
func (m *Manager) ListDir(sessionID, dir string) ([]FileEntry, string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, "", err
	}

	dir = strings.TrimSpace(dir)
	if dir == "" || dir == "." {
		if sess.HomeWD != "" {
			dir = sess.HomeWD
		} else {
			dir = sess.getRemoteWD()
		}
	} else {
		dir = normalizeRemotePath(dir)
	}

	if _, err := sess.SFTP.Stat(dir); err != nil {
		return nil, dir, fmt.Errorf("目录不存在: %s", dir)
	}

	entries, err := sess.SFTP.ReadDir(dir)
	if err != nil {
		return nil, dir, fmt.Errorf("读取目录失败: %w", err)
	}

	var list []FileEntry
	for _, e := range entries {
		if e.Name() == "." {
			continue
		}
		list = append(list, fileEntryFromSFTP(sess.SFTP, dir, e))
	}
	if list == nil {
		list = []FileEntry{}
	}

	sess.setRemoteWD(dir)
	return list, dir, nil
}

// UploadFile 上传文件到远程目录，relativePath 非空时自动创建子目录
func (m *Manager) UploadFile(sessionID, remoteDir, filename string, src io.Reader, relativePath string) error {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return err
	}

	remoteDir = normalizeRemotePath(remoteDir)
	if remoteDir == "" || remoteDir == "." {
		remoteDir = sess.getRemoteWD()
	}

	targetDir := remoteDir
	rel := normalizeUploadRelativePath(remoteDir, relativePath)
	if rel != "" {
		if dirPart := path.Dir(rel); dirPart != "." && dirPart != "" {
			targetDir = path.Join(remoteDir, dirPart)
			if err := sess.SFTP.MkdirAll(targetDir); err != nil {
				return fmt.Errorf("创建远程目录失败: %w", err)
			}
		}
	}

	remotePath := path.Join(targetDir, filename)
	return uploadAtomic(sess.SFTP, remotePath, src)
}

func uploadAtomic(c *sftp.Client, remotePath string, src io.Reader) error {
	old, err := c.Lstat(remotePath)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if old != nil {
		if !old.Mode().IsRegular() {
			return fmt.Errorf("不能覆盖目录、符号链接或特殊文件")
		}
		if _, ok := c.HasExtension("posix-rename@openssh.com"); !ok {
			return fmt.Errorf("服务器不支持安全替换，请先重命名原文件")
		}
	}
	tmp := path.Join(path.Dir(remotePath), ".zlink-"+rand.Text()+".part")
	dst, err := c.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY)
	if err != nil {
		return fmt.Errorf("创建远程临时文件失败: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = c.Remove(tmp)
		}
	}()
	if old != nil {
		if err := dst.Chmod(old.Mode().Perm()); err != nil {
			dst.Close()
			return fmt.Errorf("保留文件权限失败: %w", err)
		}
	}
	// SFTP ReadFrom 会把 ErrUnexpectedEOF 当作正常尾包。未知长度的流
	// 使用标准复制循环保留读取错误，已知长度的上传仍使用并发写入。
	sized, known := src.(interface{ Size() int64 })
	var writer io.Writer = dst
	if !known {
		writer = struct{ io.Writer }{dst}
	}
	written, writeErr := copySFTP(writer, src)
	closeErr := dst.Close()
	if err := errors.Join(writeErr, closeErr); err != nil {
		return fmt.Errorf("写入远程文件失败: %w", err)
	}
	if known && sized.Size() != written {
		return fmt.Errorf("上传时源文件大小发生变化")
	}
	if old != nil {
		err = c.PosixRename(tmp, remotePath)
	} else {
		err = c.Rename(tmp, remotePath)
	}
	if err != nil {
		return fmt.Errorf("提交远程文件失败: %w", err)
	}
	committed = true
	return nil
}

// DownloadFile 下载远程文件，返回文件内容读取器和文件大小
func (m *Manager) DownloadFile(sessionID, remotePath string) (io.ReadCloser, int64, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, 0, err
	}

	remotePath = normalizeRemotePath(remotePath)
	info, err := sess.SFTP.Stat(remotePath)
	if err != nil {
		return nil, 0, fmt.Errorf("文件不存在: %s", remotePath)
	}

	if info.IsDir() {
		return nil, 0, fmt.Errorf("不能下载目录: %s", remotePath)
	}

	src, err := sess.SFTP.Open(remotePath)
	if err != nil {
		return nil, 0, fmt.Errorf("打开远程文件失败: %w", err)
	}

	return src, info.Size(), nil
}

// NewDownloadBatch 为同一批次的所有文件分配一个独立目录。
func NewDownloadBatch() (string, error) {
	root := settings.ResolveDownloadRoot()
	if err := os.MkdirAll(root, 0755); err != nil {
		return "", err
	}
	return createBatchDir(root, time.Now())
}

func createBatchDir(root string, now time.Time) (string, error) {
	base := filepath.Join(root, now.Format("2006-01-02-15-04-05"))
	for i := 0; ; i++ {
		dir := base
		if i > 0 {
			dir = fmt.Sprintf("%s-%d", base, i)
		}
		if err := os.Mkdir(dir, 0755); err == nil {
			return dir, nil
		} else if !os.IsExist(err) {
			return "", err
		}
	}
}

func (m *Manager) DownloadToLocal(sessionID, remotePath string) (string, error) {
	dir, err := NewDownloadBatch()
	if err != nil {
		return "", err
	}
	return m.DownloadInBatch(sessionID, remotePath, dir, nil)
}

type TransferProgress func(name string, written, total int64) error

func (m *Manager) DownloadInBatch(sessionID, remotePath, dir string, progress TransferProgress) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	remotePath = normalizeRemotePath(remotePath)
	info, err := sess.SFTP.Stat(remotePath)
	if err != nil {
		return "", fmt.Errorf("读取远程文件失败: %w", err)
	}
	return downloadEntry(sess.SFTP, remotePath, dir, info, progress)
}

func downloadEntry(c *sftp.Client, remote, dir string, info os.FileInfo, progress TransferProgress) (string, error) {
	if progress != nil {
		if err := progress(remote, 0, info.Size()); err != nil {
			return "", err
		}
	}
	name := path.Base(remote)
	if !filepath.IsLocal(name) || name == "." || filepath.Base(name) != name {
		return "", fmt.Errorf("无效文件名 %q", name)
	}
	local := filepath.Join(dir, name)
	if info.IsDir() {
		if err := os.Mkdir(local, 0755); err != nil {
			return "", err
		}
		entries, err := c.ReadDir(remote)
		if err != nil {
			return "", err
		}
		for _, entry := range entries {
			if _, err := downloadEntry(c, path.Join(remote, entry.Name()), local, entry, progress); err != nil {
				return "", err
			}
		}
		return local, nil
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("不支持下载链接或特殊文件 %s", remote)
	}
	src, err := c.Open(remote)
	if err != nil {
		return "", err
	}
	defer src.Close()
	dst, err := os.OpenFile(local, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return "", err
	}
	var writer io.Writer = dst
	if progress != nil {
		writer = &downloadWriter{Writer: dst, progress: progress, name: remote, total: info.Size()}
	}
	written, writeErr := copySFTP(writer, src)
	err = errors.Join(writeErr, dst.Close())
	if err == nil && written != info.Size() {
		err = fmt.Errorf("文件大小发生变化，请重新下载")
	}
	if err != nil {
		_ = os.Remove(local)
		return "", fmt.Errorf("下载 %s 失败: %w", remote, err)
	}
	return local, nil
}

type downloadWriter struct {
	io.Writer
	progress       TransferProgress
	name           string
	written, total int64
}

func (w *downloadWriter) Write(b []byte) (int, error) {
	n, err := w.Writer.Write(b)
	w.written += int64(n)
	if e := w.progress(w.name, w.written, w.total); e != nil {
		return n, e
	}
	return n, err
}

func (s *Session) fetchRemotePWD() (string, error) {
	session, err := s.Conn.NewSession()
	if err != nil {
		return "", err
	}
	defer session.Close()

	out, err := session.Output("pwd")
	if err != nil {
		return "", err
	}
	return normalizeRemotePath(strings.TrimSpace(string(out))), nil
}

func (s *Session) getRemoteWD() string {
	s.wdMu.RLock()
	defer s.wdMu.RUnlock()
	if s.RemoteWD != "" {
		return s.RemoteWD
	}
	if s.HomeWD != "" {
		return s.HomeWD
	}
	return "/"
}

func (s *Session) setRemoteWD(p string) {
	p = normalizeRemotePath(p)
	if !isValidRemotePath(p) {
		return
	}
	s.wdMu.Lock()
	s.RemoteWD = p
	s.wdMu.Unlock()
}
