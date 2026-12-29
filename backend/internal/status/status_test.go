package status

import "testing"

func TestNormalizeHostPort(t *testing.T) {
	tests := []struct {
		host       string
		port       int
		serverType string
		wantHost   string
		wantPort   int
	}{
		{" 192.168.1.10 ", 22, "ssh", "192.168.1.10", 22},
		{"10.0.0.8:2222", 22, "ssh", "10.0.0.8", 2222},
		{"example.com", 0, "ssh", "example.com", 22},
		{"win.example.com", 0, "rdp", "win.example.com", 3389},
		{"", 3389, "rdp", "", 3389},
	}

	for _, tt := range tests {
		host, port := normalizeHostPort(tt.host, tt.port, tt.serverType)
		if host != tt.wantHost || port != tt.wantPort {
			t.Fatalf("normalizeHostPort(%q, %d, %q) = (%q, %d), want (%q, %d)",
				tt.host, tt.port, tt.serverType, host, port, tt.wantHost, tt.wantPort)
		}
	}
}

func TestProbeSelection(t *testing.T) {
	if !useSSHProbe("ssh", 2222) {
		t.Fatal("ssh type should use ssh probe")
	}
	if useSSHProbe("rdp", 22) {
		t.Fatal("rdp type should not use ssh probe on port 22")
	}
	if !useRDPProbe("rdp", 13389) {
		t.Fatal("rdp type should always use rdp probe")
	}
	if useRDPProbe("ssh", 3389) {
		t.Fatal("ssh type should use ssh probe even on port 3389")
	}
	if useRDPProbe("ssh", 22) {
		t.Fatal("ssh on port 22 should not use rdp probe")
	}
}

func TestIsRDPResponse(t *testing.T) {
	confirm := []byte{0x03, 0x00, 0x00, 0x0b, 0x06, 0xd0, 0x00, 0x00, 0x00, 0x00, 0x00}
	if !isRDPResponse(confirm) {
		t.Fatal("connection confirm should be valid rdp response")
	}

	errorPDU := []byte{0x03, 0x00, 0x00, 0x0b, 0x06, 0x80, 0x00, 0x00, 0x00, 0x00, 0x00}
	if !isRDPResponse(errorPDU) {
		t.Fatal("error pdu should still indicate rdp service")
	}

	if isRDPResponse([]byte("SSH-2.0-OpenSSH")) {
		t.Fatal("ssh banner should not be treated as rdp response")
	}
}
