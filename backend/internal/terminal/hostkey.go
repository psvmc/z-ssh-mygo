package terminal

import (
	"crypto/sha256"
	"fmt"
	"golang.org/x/crypto/ssh"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"z-ssh-mygo/backend/internal/database"
)

var pinLock sync.Mutex

func (m *Manager) checkHostKey(addr string, _ net.Addr, key ssh.PublicKey) error {
	pinLock.Lock()
	defer pinLock.Unlock()
	dir := filepath.Join(database.DataDir(), "ssh-hosts")
	file := filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256([]byte(addr))))
	raw, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	previous, current := strings.TrimSpace(string(raw)), ssh.FingerprintSHA256(key)
	if previous == current {
		return nil
	}
	if m.ConfirmHost == nil || !m.ConfirmHost(addr, previous, current) {
		return fmt.Errorf("未信任 %s 的 SSH 主机指纹", addr)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, "pin-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(current)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), file)
}
