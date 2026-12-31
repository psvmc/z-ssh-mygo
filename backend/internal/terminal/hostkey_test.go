package terminal

import (
	"crypto/ed25519"
	"crypto/rand"
	"golang.org/x/crypto/ssh"
	"testing"
	"z-ssh-mygo/backend/internal/database"
)

func TestHostPin(t *testing.T) {
	t.Setenv("ZLINK_DATA_DIR", t.TempDir())
	if err := database.Init(); err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	key := func() ssh.PublicKey {
		p, _, _ := ed25519.GenerateKey(rand.Reader)
		k, _ := ssh.NewPublicKey(p)
		return k
	}
	m := NewManager()
	one, two := key(), key()
	verify := func(k ssh.PublicKey) error { return m.checkHostKey("localhost:22", nil, k) }
	if verify(one) == nil {
		t.Fatal("trusted unknown")
	}
	calls := 0
	m.ConfirmHost = func(_, old, next string) bool { calls++; return old == "" }
	if verify(one) != nil || verify(one) != nil || verify(two) == nil || verify(one) != nil || calls != 2 {
		t.Fatal("wrong pin decisions", calls)
	}
}
