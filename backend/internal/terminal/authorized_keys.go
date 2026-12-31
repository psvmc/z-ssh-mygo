package terminal

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"strings"

	"z-ssh-mygo/backend/internal/sshhome"
)

// InstallPublicKeyResult 上传公钥结果
type InstallPublicKeyResult struct {
	PubKeyFile string `json:"pub_key_file"`
	RemotePath string `json:"remote_path"`
	Already    bool   `json:"already"`
	Generated  bool   `json:"generated,omitempty"`
}

// InstallAuthorizedPublicKey 将本机 ~/.ssh 公钥写入远程 authorized_keys
func (m *Manager) InstallAuthorizedPublicKey(sessionID string) (*InstallPublicKeyResult, error) {
	sess, err := m.getSession(sessionID)
	if err != nil {
		return nil, err
	}

	if sess.ServerAuthMethod == "key" {
		return nil, fmt.Errorf("当前服务器已配置密钥登录，无需上传公钥")
	}

	pub, generated, err := sshhome.EnsurePublicKey()
	if err != nil {
		return nil, err
	}
	result, err := appendAuthorizedPublicKeyLine(sess, pub.Content, pub.Name)
	if err != nil {
		if generated {
			return nil, fmt.Errorf("本机 Ed25519 密钥已生成，公钥上传失败: %w", err)
		}
		return nil, err
	}
	result.Generated = generated
	return result, nil
}

// InstallCrossServerTrust 将源服务器公钥写入目标服务器 authorized_keys，便于 scp 免密
func (m *Manager) InstallCrossServerTrust(sourceSessionID string, targetServerID int64) (*InstallPublicKeyResult, error) {
	srcSess, err := m.getSession(sourceSessionID)
	if err != nil {
		return nil, err
	}
	if targetServerID <= 0 {
		return nil, fmt.Errorf("请选择目标服务器")
	}
	if srcSess.ServerID == targetServerID {
		return nil, fmt.Errorf("源服务器与目标服务器不能相同")
	}

	pubLine, pubFile, generated, err := ensureRemoteDefaultPublicKey(srcSess)
	if err != nil {
		return nil, err
	}

	targetSessionID, ephemeral, err := m.getOrCreateSessionForServer(targetServerID)
	if err != nil {
		return nil, err
	}
	if ephemeral {
		defer m.RemoveEphemeralSession(targetSessionID)
	}

	dstSess, err := m.getSession(targetSessionID)
	if err != nil {
		return nil, err
	}
	result, err := appendAuthorizedPublicKeyLine(dstSess, pubLine, pubFile)
	if err != nil {
		return nil, err
	}
	if generated {
		result.Generated = true
	}
	return result, nil
}

func remoteSSHHome(sess *Session) (string, error) {
	home := strings.TrimSpace(sess.HomeWD)
	if home == "" {
		home = sess.getRemoteWD()
	}
	if home == "" {
		return "", fmt.Errorf("无法确定源服务器用户主目录")
	}
	return home, nil
}

func ensureRemoteDefaultPublicKey(sess *Session) (string, string, bool, error) {
	pubLine, pubFile, err := readRemoteDefaultPublicKey(sess)
	if err == nil {
		return pubLine, pubFile, false, nil
	}

	if err := recoverRemotePublicKeyFromPrivate(sess); err == nil {
		pubLine, pubFile, err = readRemoteDefaultPublicKey(sess)
		if err == nil {
			return pubLine, pubFile, false, nil
		}
	}

	if err := generateRemoteSSHKeyPair(sess); err != nil {
		return "", "", false, fmt.Errorf("源服务器未找到公钥且自动生成失败: %w", err)
	}
	pubLine, pubFile, err = readRemoteDefaultPublicKey(sess)
	if err != nil {
		return "", "", true, fmt.Errorf("密钥已生成但读取公钥失败: %w", err)
	}
	return pubLine, pubFile, true, nil
}

var remoteKeyPairs = []struct {
	priv string
	pub  string
}{
	{"id_ed25519", "id_ed25519.pub"},
	{"id_rsa", "id_rsa.pub"},
	{"id_ecdsa", "id_ecdsa.pub"},
	{"id_dsa", "id_dsa.pub"},
}

func recoverRemotePublicKeyFromPrivate(sess *Session) error {
	home, err := remoteSSHHome(sess)
	if err != nil {
		return err
	}
	sshDir := path.Join(home, ".ssh")
	for _, pair := range remoteKeyPairs {
		privPath := path.Join(sshDir, pair.priv)
		pubPath := path.Join(sshDir, pair.pub)
		if _, err := sess.SFTP.Stat(privPath); err != nil {
			continue
		}
		if data, err := readRemoteFile(sess, pubPath); err == nil && strings.TrimSpace(string(data)) != "" {
			continue
		}
		cmd := fmt.Sprintf("ssh-keygen -y -f %s", shellQuote(privPath))
		session, err := sess.Conn.NewSession()
		if err != nil {
			return err
		}
		out, err := session.Output(cmd)
		session.Close()
		if err != nil {
			return fmt.Errorf("从私钥 %s 恢复公钥失败: %w", pair.priv, err)
		}
		pubLine := strings.TrimSpace(string(out))
		if pubLine == "" {
			return fmt.Errorf("从私钥 %s 恢复公钥为空", pair.priv)
		}
		if err := writeRemoteFile(sess, pubPath, []byte(pubLine+"\n")); err != nil {
			return fmt.Errorf("写入公钥 %s 失败: %w", pair.pub, err)
		}
		_ = sess.SFTP.Chmod(pubPath, 0644)
		return nil
	}
	return fmt.Errorf("未找到可恢复的私钥")
}

func generateRemoteSSHKeyPair(sess *Session) error {
	home, err := remoteSSHHome(sess)
	if err != nil {
		return err
	}
	sshDir := path.Join(home, ".ssh")
	keyPath := path.Join(sshDir, "id_ed25519")
	if err := sess.SFTP.MkdirAll(sshDir); err != nil {
		return fmt.Errorf("创建 .ssh 目录失败: %w", err)
	}
	_ = sess.SFTP.Chmod(sshDir, 0700)

	if _, err := sess.SFTP.Stat(keyPath); err == nil {
		return fmt.Errorf("存在私钥但无法恢复公钥，请检查 %s", sshDir)
	}
	for _, pair := range remoteKeyPairs {
		if pair.priv == "id_ed25519" {
			continue
		}
		if _, err := sess.SFTP.Stat(path.Join(sshDir, pair.priv)); err == nil {
			return fmt.Errorf("存在私钥 %s 但无法恢复公钥", pair.priv)
		}
	}

	cmd := fmt.Sprintf(
		"ssh-keygen -t ed25519 -f %s -N '' -q -C 'zlink-migrate'",
		shellQuote(keyPath),
	)
	if err := sess.runCommand(cmd); err != nil {
		return err
	}
	_ = sess.SFTP.Chmod(keyPath, 0600)
	pubPath := keyPath + ".pub"
	_ = sess.SFTP.Chmod(pubPath, 0644)
	return nil
}

func readRemoteDefaultPublicKey(sess *Session) (string, string, error) {
	home, err := remoteSSHHome(sess)
	if err != nil {
		return "", "", err
	}
	sshDir := path.Join(home, ".ssh")
	for _, pair := range remoteKeyPairs {
		pubPath := path.Join(sshDir, pair.pub)
		data, err := readRemoteFile(sess, pubPath)
		if err != nil {
			continue
		}
		pubLine := strings.TrimSpace(string(data))
		if pubLine != "" {
			return pubLine, pair.pub, nil
		}
	}
	return "", "", fmt.Errorf("源服务器 ~/.ssh 下未找到可用公钥")
}

func appendAuthorizedPublicKeyLine(sess *Session, pubLine, pubKeyFile string) (*InstallPublicKeyResult, error) {
	pubLine = strings.TrimSpace(pubLine)
	if pubLine == "" {
		return nil, fmt.Errorf("公钥内容为空")
	}

	home := strings.TrimSpace(sess.HomeWD)
	if home == "" {
		home = sess.getRemoteWD()
	}
	if home == "" {
		return nil, fmt.Errorf("无法确定远程用户主目录")
	}

	sshDir := path.Join(home, ".ssh")
	authPath := path.Join(sshDir, "authorized_keys")

	if err := sess.SFTP.MkdirAll(sshDir); err != nil {
		return nil, fmt.Errorf("创建 .ssh 目录失败: %v", err)
	}
	_ = sess.SFTP.Chmod(sshDir, 0700)

	existing, err := readRemoteFile(sess, authPath)
	if err != nil {
		if !isRemoteNotExist(err) {
			return nil, fmt.Errorf("读取 authorized_keys 失败: %v", err)
		}
		existing = nil
	}

	if authorizedKeysContains(existing, pubLine) {
		_ = sess.SFTP.Chmod(authPath, 0600)
		return &InstallPublicKeyResult{
			PubKeyFile: pubKeyFile,
			RemotePath: authPath,
			Already:    true,
		}, nil
	}

	var buf bytes.Buffer
	buf.Write(existing)
	if len(existing) > 0 && existing[len(existing)-1] != '\n' {
		buf.WriteByte('\n')
	}
	buf.WriteString(pubLine)
	buf.WriteByte('\n')

	if err := writeRemoteFile(sess, authPath, buf.Bytes()); err != nil {
		return nil, fmt.Errorf("写入 authorized_keys 失败: %v", err)
	}
	_ = sess.SFTP.Chmod(authPath, 0600)

	return &InstallPublicKeyResult{
		PubKeyFile: pubKeyFile,
		RemotePath: authPath,
		Already:    false,
	}, nil
}

func readRemoteFile(sess *Session, remotePath string) ([]byte, error) {
	f, err := sess.SFTP.Open(remotePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}

func writeRemoteFile(sess *Session, remotePath string, data []byte) error {
	f, err := sess.SFTP.OpenFile(remotePath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(data)
	return err
}

func isRemoteNotExist(err error) bool {
	if err == nil {
		return false
	}
	if os.IsNotExist(err) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "no such file") || strings.Contains(msg, "not found")
}

func authorizedKeysContains(existing []byte, pubLine string) bool {
	for _, line := range strings.Split(string(existing), "\n") {
		if strings.TrimSpace(line) == pubLine {
			return true
		}
	}
	return false
}
