package terminal

import (
	"errors"
	"testing"
)

func TestIsPermissionError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"sftp permission denied", errors.New("sftp: Create \"/etc/nginx/nginx.conf\": Permission denied"), true},
		{"sftp status 3", errors.New("sftp: status 3"), true},
		{"access denied", errors.New("Access denied"), true},
		{"operation not permitted", errors.New("operation not permitted"), true},
		{"other error", errors.New("no such file"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isPermissionError(tt.err); got != tt.want {
				t.Fatalf("isPermissionError(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestIsSudoPasswordRequired(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"missing password", errSudoPasswordRequired, true},
		{"wrong password", errSudoAuthFailed, true},
		{"wrapped", errors.Join(errors.New("save"), errSudoAuthFailed), true},
		{"other", errors.New("permission denied"), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := IsSudoPasswordRequired(tt.err); got != tt.want {
				t.Fatalf("IsSudoPasswordRequired(%v) = %v, want %v", tt.err, got, tt.want)
			}
		})
	}
}

func TestParseRemoteStatOutput(t *testing.T) {
	tests := []struct {
		name     string
		out      string
		wantUID  string
		wantGID  string
		wantMode string
		wantOK   bool
	}{
		{"linux stat", "0 0 644\n", "0", "0", "644", true},
		{"bsd stat", "1000 1001 600\r\n", "1000", "1001", "600", true},
		{"invalid mode", "0 0 644abc", "", "", "", false},
		{"error text", "stat: cannot stat '/etc/x': No such file", "", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			u, g, m, ok := parseRemoteStatOutput(tt.out)
			if ok != tt.wantOK || u != tt.wantUID || g != tt.wantGID || m != tt.wantMode {
				t.Fatalf("parseRemoteStatOutput(%q) = (%q,%q,%q,%v), want (%q,%q,%q,%v)",
					tt.out, u, g, m, ok, tt.wantUID, tt.wantGID, tt.wantMode, tt.wantOK)
			}
		})
	}
}

func TestEditLocalFileNameStable(t *testing.T) {
	a := editLocalFileName("/etc/nginx/nginx.conf", "nginx.conf")
	b := editLocalFileName("/etc/nginx/nginx.conf", "nginx.conf")
	c := editLocalFileName("/etc/nginx/other.conf", "nginx.conf")
	if a != b || a == c {
		t.Fatalf("editLocalFileName should be stable per remote path: %q, %q, %q", a, b, c)
	}
}
