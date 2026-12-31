package sshhome

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/crypto/ssh"
)

var keyMu sync.Mutex

// EnsurePublicKey 仅在用户确认上传后调用。返回值只包含公钥和是否新建了密钥对。
func EnsurePublicKey() (LocalKey, bool, error) {
	keyMu.Lock()
	defer keyMu.Unlock()
	home, err := os.UserHomeDir()
	if err != nil {
		return LocalKey{}, false, err
	}
	dir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return LocalKey{}, false, fmt.Errorf("创建本机 .ssh 目录失败: %w", err)
	}
	pub, err := DefaultPublicKey()
	if err == nil {
		// 只允许写入单条合法公钥，避免将文件中其他内容一并上传。
		if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(pub.Content)); err != nil || strings.ContainsAny(pub.Content, "\r\n") {
			return LocalKey{}, false, fmt.Errorf("本机公钥 %s 格式无效", pub.Name)
		}
		return pub, false, nil
	}
	if !errors.Is(err, errNoPublicKeys) {
		return LocalKey{}, false, err
	}

	keys, err := ListPrivateKeys()
	if err == nil {
		for _, key := range keys {
			signer, err := ssh.ParsePrivateKey([]byte(key.Content))
			if err == nil {
				return savePublicKey(key.Path, signer.PublicKey(), false)
			}
			var encrypted *ssh.PassphraseMissingError
			if errors.As(err, &encrypted) && encrypted.PublicKey != nil {
				return savePublicKey(key.Path, encrypted.PublicKey, false)
			}
		}
		return LocalKey{}, false, errors.New("无法从本机私钥恢复公钥，请检查私钥或补充对应的 .pub 文件")
	}
	if !errors.Is(err, errNoPrivateKeys) {
		return LocalKey{}, false, err
	}
	path := filepath.Join(dir, "id_ed25519")
	if _, err := os.Lstat(path + ".pub"); !os.IsNotExist(err) {
		return LocalKey{}, false, errors.New("无法创建 id_ed25519.pub，请检查已有文件和目录权限")
	}
	public, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return LocalKey{}, false, err
	}
	key, err := ssh.NewPublicKey(public)
	if err != nil {
		return LocalKey{}, false, err
	}
	block, err := ssh.MarshalPrivateKey(private, "ZLink")
	if err != nil {
		return LocalKey{}, false, err
	}
	f, err := createPrivateKey(path)
	if err != nil {
		return LocalKey{}, false, fmt.Errorf("创建本机私钥失败，不会覆盖已有文件: %w", err)
	}
	if err := writeNewFile(f, pem.EncodeToMemory(block)); err != nil {
		return LocalKey{}, false, fmt.Errorf("保存本机私钥失败: %w", err)
	}
	return savePublicKey(path, key, true)
}

func savePublicKey(path string, key ssh.PublicKey, generated bool) (LocalKey, bool, error) {
	path += ".pub"
	data := ssh.MarshalAuthorizedKey(key)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err == nil {
		err = writeNewFile(f, data)
	}
	if err != nil {
		return LocalKey{}, generated, fmt.Errorf("私钥已保留，保存公钥失败: %w", err)
	}
	return LocalKey{Name: filepath.Base(path), Path: path, Content: strings.TrimSpace(string(data))}, generated, nil
}

func writeNewFile(f *os.File, data []byte) error {
	_, err := f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}
