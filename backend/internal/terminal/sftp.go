package terminal

import (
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
	dst, err := sess.SFTP.Create(remotePath)
	if err != nil {
		return fmt.Errorf("创建远程文件失败: %w", err)
	}
	defer dst.Close()

	if _, err := copySFTP(dst, src); err != nil {
		return fmt.Errorf("写入远程文件失败: %w", err)
	}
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

func getDownloadBasePath() string {
	// 年月日-时分秒（避免 Windows 路径非法字符 :）
	dirName := time.Now().Format("2006-01-02-15-04-05")
	return filepath.Join(settings.ResolveDownloadRoot(), dirName)
}

// DownloadToLocal 下载远程文件或目录到本地，返回本地路径
func (m *Manager) DownloadToLocal(sessionID, remotePath string) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}

	remotePath = normalizeRemotePath(remotePath)
	info, err := sess.SFTP.Stat(remotePath)
	if err != nil {
		return "", fmt.Errorf("路径不存在: %s", remotePath)
	}

	basePath := getDownloadBasePath()
	if err := os.MkdirAll(basePath, 0755); err != nil {
		return "", fmt.Errorf("创建本地目录失败: %w", err)
	}

	if info.IsDir() {
		return m.downloadFolderToLocal(sess, remotePath, basePath)
	}
	return m.downloadFileToLocal(sess, remotePath, basePath)
}

func (m *Manager) downloadFileToLocal(sess *Session, remotePath, basePath string) (string, error) {
	filename := filepath.Base(remotePath)
	localPath := filepath.Join(basePath, filename)

	src, err := sess.SFTP.Open(remotePath)
	if err != nil {
		return "", fmt.Errorf("打开远程文件失败: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(localPath)
	if err != nil {
		return "", fmt.Errorf("创建本地文件失败: %w", err)
	}
	defer dst.Close()

	if _, err := copySFTP(dst, src); err != nil {
		return "", fmt.Errorf("写入本地文件失败: %w", err)
	}

	return localPath, nil
}

func (m *Manager) downloadFolderToLocal(sess *Session, remotePath, basePath string) (string, error) {
	folderName := filepath.Base(remotePath)
	if folderName == "." || folderName == string(filepath.Separator) {
		folderName = filepath.Base(strings.TrimSuffix(remotePath, "/"))
	}
	localRoot := filepath.Join(basePath, folderName)
	if err := os.MkdirAll(localRoot, 0755); err != nil {
		return "", fmt.Errorf("创建本地目录失败: %w", err)
	}
	if err := downloadDirRecursive(sess.SFTP, remotePath, localRoot); err != nil {
		return "", err
	}
	return localRoot, nil
}

func downloadDirRecursive(sftpClient *sftp.Client, remotePath, localPath string) error {
	entries, err := sftpClient.ReadDir(remotePath)
	if err != nil {
		return fmt.Errorf("读取目录失败: %w", err)
	}

	for _, entry := range entries {
		remoteEntryPath := path.Join(remotePath, entry.Name())
		localEntryPath := filepath.Join(localPath, entry.Name())

		if entry.IsDir() {
			if err := os.MkdirAll(localEntryPath, 0755); err != nil {
				return fmt.Errorf("创建本地目录失败: %w", err)
			}
			if err := downloadDirRecursive(sftpClient, remoteEntryPath, localEntryPath); err != nil {
				return err
			}
			continue
		}
		if err := downloadRemoteFileToPath(sftpClient, remoteEntryPath, localEntryPath); err != nil {
			return err
		}
	}
	return nil
}

func downloadRemoteFileToPath(sftpClient *sftp.Client, remotePath, localPath string) error {
	src, err := sftpClient.Open(remotePath)
	if err != nil {
		return fmt.Errorf("打开远程文件失败: %w", err)
	}
	defer src.Close()

	dst, err := os.Create(localPath)
	if err != nil {
		return fmt.Errorf("创建本地文件失败: %w", err)
	}
	defer dst.Close()

	if _, err := copySFTP(dst, src); err != nil {
		return fmt.Errorf("写入本地文件失败: %w", err)
	}
	return nil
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
