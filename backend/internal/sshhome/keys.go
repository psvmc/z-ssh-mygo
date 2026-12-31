package sshhome

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/crypto/ssh"
)

var errNoPrivateKeys = errors.New("未找到可用私钥")
var errNoPublicKeys = errors.New("未找到公钥文件（*.pub）")

var preferredKeyNames = []string{"id_ed25519", "id_rsa", "id_ecdsa"}

var preferredPubKeyNames = []string{"id_ed25519.pub", "id_rsa.pub", "id_ecdsa.pub"}

var skipNames = map[string]bool{
	"config":          true,
	"known_hosts":     true,
	"known_hosts.old": true,
	"authorized_keys": true,
}

// LocalKey 用户 ~/.ssh 目录中的私钥
type LocalKey struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

// ListPrivateKeys 扫描用户主目录 .ssh 下的私钥文件
func ListPrivateKeys() ([]LocalKey, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("无法获取用户主目录: %w", err)
	}
	sshDir := filepath.Join(home, ".ssh")
	entries, err := os.ReadDir(sshDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("未找到 .ssh 目录: %s", sshDir)
		}
		return nil, fmt.Errorf("读取 .ssh 目录失败: %w", err)
	}

	byName := make(map[string]LocalKey)
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if skipNames[name] || strings.HasSuffix(name, ".pub") {
			continue
		}
		path := filepath.Join(sshDir, name)
		content, err := os.ReadFile(path)
		if err != nil || !isPrivateKey(content) {
			continue
		}
		byName[name] = LocalKey{Name: name, Path: path, Content: string(content)}
	}

	if len(byName) == 0 {
		return nil, fmt.Errorf("%s 中%w", sshDir, errNoPrivateKeys)
	}

	var keys []LocalKey
	for _, pref := range preferredKeyNames {
		if k, ok := byName[pref]; ok {
			keys = append(keys, k)
			delete(byName, pref)
		}
	}
	var rest []string
	for name := range byName {
		rest = append(rest, name)
	}
	sort.Strings(rest)
	for _, name := range rest {
		keys = append(keys, byName[name])
	}
	return keys, nil
}

// ListPublicKeys 扫描用户主目录 .ssh 下的公钥文件（*.pub）
func ListPublicKeys() ([]LocalKey, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("无法获取用户主目录: %w", err)
	}
	sshDir := filepath.Join(home, ".ssh")
	entries, err := os.ReadDir(sshDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("未找到 .ssh 目录: %s", sshDir)
		}
		return nil, fmt.Errorf("读取 .ssh 目录失败: %w", err)
	}

	byName := make(map[string]LocalKey)
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		if !strings.HasSuffix(name, ".pub") || skipNames[name] {
			continue
		}
		path := filepath.Join(sshDir, name)
		content, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		line := strings.TrimSpace(string(content))
		if line == "" || (!strings.HasPrefix(line, "ssh-") && !strings.HasPrefix(line, "ecdsa-")) {
			continue
		}
		byName[name] = LocalKey{Name: name, Path: path, Content: line}
	}

	if len(byName) == 0 {
		return nil, fmt.Errorf("%s 中%w", sshDir, errNoPublicKeys)
	}

	var keys []LocalKey
	for _, pref := range preferredPubKeyNames {
		if k, ok := byName[pref]; ok {
			keys = append(keys, k)
			delete(byName, pref)
		}
	}
	var rest []string
	for name := range byName {
		rest = append(rest, name)
	}
	sort.Strings(rest)
	for _, name := range rest {
		keys = append(keys, byName[name])
	}
	return keys, nil
}

// DefaultPublicKey 返回优先使用的本地公钥
func DefaultPublicKey() (LocalKey, error) {
	keys, err := ListPublicKeys()
	if err != nil {
		return LocalKey{}, err
	}
	return keys[0], nil
}

func isPrivateKey(data []byte) bool {
	text := string(data)
	if strings.Contains(text, "PRIVATE KEY") {
		return true
	}
	if _, err := ssh.ParsePrivateKey(data); err == nil {
		return true
	}
	_, err := ssh.ParseRawPrivateKey(data)
	return err == nil
}
