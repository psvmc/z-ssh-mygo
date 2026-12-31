package sshhome

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func isolatedSSHDir(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if actual, err := os.UserHomeDir(); err != nil || actual != home {
		t.Fatal("expected isolated home")
	}
	return filepath.Join(home, ".ssh")
}

func TestEnsurePublicKey(t *testing.T) {
	dir := isolatedSSHDir(t)
	pub, generated, err := EnsurePublicKey()
	if err != nil || !generated || pub.Name != "id_ed25519.pub" {
		t.Fatalf("generate: %v, generated=%v", err, generated)
	}
	path := filepath.Join(dir, "id_ed25519")
	private, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.ParsePrivateKey(private)
	if err != nil {
		t.Fatal(err)
	}
	if signer.PublicKey().Type() != ssh.KeyAlgoED25519 || strings.TrimSpace(string(ssh.MarshalAuthorizedKey(signer.PublicKey()))) != pub.Content {
		t.Fatal("private and public key mismatch")
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil || info.Mode().Perm() != 0600 {
			t.Fatal("unexpected private key permissions")
		}
	}
	if err := os.Remove(pub.Path); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		got, generated, err := EnsurePublicKey()
		if err != nil || generated || got != pub {
			t.Fatalf("recover/reuse: %v", err)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(after, private) {
			t.Fatal("private key changed")
		}
	}
}

func TestEnsurePublicKeyPreservesExistingFiles(t *testing.T) {
	for _, name := range []string{"id_ed25519", "id_ed25519.pub"} {
		t.Run(name, func(t *testing.T) {
			dir := isolatedSSHDir(t)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, []byte("existing"), 0600); err != nil {
				t.Fatal(err)
			}
			if _, _, err := EnsurePublicKey(); err == nil {
				t.Fatal("expected conflict")
			}
			after, err := os.ReadFile(path)
			if err != nil || string(after) != "existing" {
				t.Fatal("file overwritten")
			}
		})
	}
}
