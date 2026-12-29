package terminal

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path"
	"strings"
)

// ErrSudoPasswordRequired 表示执行需要 root 权限但当前会话尚未提供 sudo 密码
var ErrSudoPasswordRequired = errors.New("需要 sudo 密码才能执行")

// RunElevatedCommand 在远程主机执行需要 root 权限的命令：
// 优先直接执行（当前用户已是 root 或具备权限），其次免密 sudo，最后使用会话内存缓存的 sudo 密码
func (m *Manager) RunElevatedCommand(sessionID, cmd string) (string, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return "", err
	}
	return runElevated(sess, cmd)
}

func runElevated(sess *Session, cmd string) (string, error) {
	out, err := runCommandWithStdin(sess, cmd, "")
	if err == nil {
		return out, nil
	}
	if !isPermissionError(err) && !isAuthOrPermissionError(out) {
		return out, err
	}

	output, sudoErr := runCommandWithStdin(sess, "sudo -n -p '' -- sh -c "+shellQuote(cmd), "")
	if sudoErr == nil {
		return output, nil
	}
	lower := strings.ToLower(output)
	if strings.Contains(lower, "command not found") || strings.Contains(lower, "sudo: not found") {
		return output, fmt.Errorf("远程服务器未安装 sudo，无法提权执行")
	}

	password := sess.getSudoPassword()
	if password == "" {
		return output, ErrSudoPasswordRequired
	}
	output, err = runCommandWithStdin(sess, "sudo -S -p '' -- sh -c "+shellQuote(cmd), password+"\n")
	if err == nil {
		return output, nil
	}
	sess.clearSudoPassword()
	lower = strings.ToLower(output)
	if isSudoAuthFailureOutput(lower) {
		return output, errSudoAuthFailed
	}
	return output, fmt.Errorf("sudo 执行失败: %s", strings.TrimSpace(output))
}

// isAuthOrPermissionError 识别 polkit / systemd / sudo / 文件系统等权限认证失败信息
func isAuthOrPermissionError(text string) bool {
	msg := strings.ToLower(text)
	return strings.Contains(msg, "permission denied") ||
		strings.Contains(msg, "permission") ||
		strings.Contains(msg, "access denied") ||
		strings.Contains(msg, "operation not permitted") ||
		strings.Contains(msg, "authentication is required") ||
		strings.Contains(msg, "interactive authentication") ||
		strings.Contains(msg, "not authorized") ||
		strings.Contains(msg, "authorization required") ||
		strings.Contains(msg, "must be root") ||
		strings.Contains(msg, "only root") ||
		strings.Contains(msg, "sftp: status 3")
}

func isSudoAuthFailureOutput(lower string) bool {
	return strings.Contains(lower, "try again") ||
		strings.Contains(lower, "incorrect") ||
		strings.Contains(lower, "sorry") ||
		strings.Contains(lower, "密码错误") ||
		strings.Contains(lower, "认证失败")
}

// uploadTempRemoteFile 将敏感数据上传到当前用户可写的临时文件（0600），供远程命令通过重定向读取
func uploadTempRemoteFile(sess *Session, data []byte) (string, error) {
	var randBytes [8]byte
	if _, err := rand.Read(randBytes[:]); err != nil {
		return "", err
	}
	name := fmt.Sprintf("zlink-tmp-%d-%s", os.Getpid(), hex.EncodeToString(randBytes[:]))
	dirs := []string{"/tmp"}
	if sess.HomeWD != "" && sess.HomeWD != "/tmp" {
		dirs = append(dirs, sess.HomeWD)
	}
	var lastErr error
	for _, dir := range dirs {
		tmpPath := path.Join(dir, name)
		f, err := sess.SFTP.Create(tmpPath)
		if err != nil {
			lastErr = err
			continue
		}
		_, writeErr := f.Write(data)
		_ = f.Chmod(0600)
		closeErr := f.Close()
		if writeErr == nil && closeErr == nil {
			return tmpPath, nil
		}
		_ = sess.SFTP.Remove(tmpPath)
		if writeErr != nil {
			lastErr = writeErr
		} else {
			lastErr = closeErr
		}
	}
	return "", fmt.Errorf("上传临时文件失败: %w", lastErr)
}

// buildShellCommand 逐项进行 shell 转义后拼接命令
func buildShellCommand(parts ...string) string {
	quoted := make([]string, 0, len(parts))
	for _, p := range parts {
		quoted = append(quoted, shellQuote(p))
	}
	return strings.Join(quoted, " ")
}
