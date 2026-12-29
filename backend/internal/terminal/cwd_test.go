package terminal

import "testing"

func TestParseLastCommand(t *testing.T) {
	tests := []struct {
		name    string
		chunk   string
		wantCmd string
		wantArg string
	}{
		{name: "cd only", chunk: "cd\n", wantCmd: "cd"},
		{name: "cd with path", chunk: "cd /var/log\r\n", wantCmd: "cd", wantArg: "/var/log"},
		{name: "icd file panel", chunk: "icd -- /data/app\n", wantCmd: "cd", wantArg: "/data/app"},
		{name: "icd quoted", chunk: "icd -- '/data/my dir'\n", wantCmd: "cd", wantArg: "/data/my dir"},
		{name: "cd home", chunk: "cd ~\n", wantCmd: "cd", wantArg: "~"},
		{name: "cd parent slash", chunk: "cd ../\r", wantCmd: "cd", wantArg: "../"},
		{name: "cd parent", chunk: "cd ..\r", wantCmd: "cd", wantArg: ".."},
		{name: "manual pwd", chunk: "pwd\r", wantCmd: "pwd", wantArg: ""},
		{name: "pwd with flag", chunk: "pwd -P\r", wantCmd: "pwd", wantArg: ""},
		{name: "lsof port", chunk: "lsof -i:11\n", wantCmd: "", wantArg: ""},
		{name: "lsof crlf", chunk: "lsof -i:11\r", wantCmd: "", wantArg: ""},
		{name: "history recall enter", chunk: "\x1b[A\r", wantCmd: "", wantArg: ""},
		{name: "history recall then lsof", chunk: "\x1b[Alsof -i:11\r", wantCmd: "", wantArg: ""},
		{name: "compound cd", chunk: "cd /tmp && ls\n", wantCmd: "", wantArg: ""},
		{name: "sudo cd ignored", chunk: "sudo cd /tmp\n", wantCmd: "", wantArg: ""},
		{name: "bracketed paste lsof", chunk: "\x1b[200~lsof -i:11\x1b[201~\n", wantCmd: "", wantArg: ""},
		{name: "cd edited with backspace", chunk: "cd /data/tools\x7f\x7f\x7f\x7f\x7fother\r", wantCmd: "cd", wantArg: "/data/other"},
		{name: "cd edited with bs", chunk: "cd /data/tools\b\b\b\b\bother\r", wantCmd: "cd", wantArg: "/data/other"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cmd, arg := parseLastCommand(tt.chunk)
			if cmd != tt.wantCmd || arg != tt.wantArg {
				t.Fatalf("parseLastCommand(%q) = (%q, %q), want (%q, %q)",
					tt.chunk, cmd, arg, tt.wantCmd, tt.wantArg)
			}
		})
	}
}

func TestCanResolveCDStatically(t *testing.T) {
	tests := []struct {
		arg  string
		want bool
	}{
		{"/var/log", true},
		{"../", true},
		{"..", true},
		{"subdir", true},
		{"~/tmp", true},
		{"", true},
		{"-", false},
		{"$HOME", false},
		{"${HOME}/tmp", false},
	}

	for _, tt := range tests {
		got := canResolveCDStatically(tt.arg)
		if got != tt.want {
			t.Fatalf("canResolveCDStatically(%q) = %v, want %v", tt.arg, got, tt.want)
		}
	}
}

func TestResolveCDAbsolute(t *testing.T) {
	got := resolveCD("/home/user/app", "/home/user", "/var/log")
	if got != "/var/log" {
		t.Fatalf("resolveCD absolute = %q, want /var/log", got)
	}
}

func TestResolveCDParent(t *testing.T) {
	got := resolveCD("/data/tools", "/home/user", "..")
	if got != "/data" {
		t.Fatalf("resolveCD parent = %q, want /data", got)
	}
}

func TestResolveCDSanitizeNestedCD(t *testing.T) {
	got := resolveCD("/data/tools", "/home/user", "cd ..")
	if got != "/data" {
		t.Fatalf("resolveCD nested cd = %q, want /data", got)
	}
}

func TestIsValidRemotePath(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"/data/tools", true},
		{"/data/tools/cd ..", false},
		{"/var/log", true},
		{"", false},
		{"/tmp/foo bar", false},
	}
	for _, tt := range tests {
		got := isValidRemotePath(tt.path)
		if got != tt.want {
			t.Fatalf("isValidRemotePath(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestSanitizeCDArg(t *testing.T) {
	tests := []struct {
		arg  string
		want string
	}{
		{"..", ".."},
		{"cd ..", ".."},
		{"cd cd /tmp", "/tmp"},
		{"../", "../"},
	}
	for _, tt := range tests {
		got := sanitizeCDArg(tt.arg)
		if got != tt.want {
			t.Fatalf("sanitizeCDArg(%q) = %q, want %q", tt.arg, got, tt.want)
		}
	}
}

func TestParseCDArg(t *testing.T) {
	tests := []struct {
		line string
		want string
	}{
		{"cd /data/", "/data/"},
		{"cd  /var/log", "/var/log"},
		{"cd /da\t", "/da"},
		{"cd", ""},
		{"cdfoo", ""},
	}

	for _, tt := range tests {
		got := parseCDArg(tt.line)
		if got != tt.want {
			t.Fatalf("parseCDArg(%q) = %q, want %q", tt.line, got, tt.want)
		}
	}
}

func TestCDInputHasTab(t *testing.T) {
	if !cdInputHasTab("cd /da\t\r") {
		t.Fatal("expected tab in cd input")
	}
	if cdInputHasTab("cd /data/\r") {
		t.Fatal("did not expect tab")
	}
}

func TestApplyTerminalLineEditing(t *testing.T) {
	got := applyTerminalLineEditing("cd /data/tools\x7f\x7f\x7f\x7f\x7fother\r")
	want := "cd /data/other\r"
	if got != want {
		t.Fatalf("applyTerminalLineEditing = %q, want %q", got, want)
	}
}

func TestLooksLikeCDAttempt(t *testing.T) {
	if !looksLikeCDAttempt("cd /tmp\r") {
		t.Fatal("expected cd attempt")
	}
	if looksLikeCDAttempt("ls\r") {
		t.Fatal("did not expect cd attempt")
	}
}

func TestCDInputNeedsPWDSync(t *testing.T) {
	if !cdInputNeedsPWDSync("cd /da\t\r", "/da", "/da") {
		t.Fatal("tab completion should need pwd")
	}
	if cdInputNeedsPWDSync("cd /data/tools\x7f\x7f\x7f\x7f\x7fother\r", "/data/other", "/data/other") {
		t.Fatal("backspace-edited cd should not need pwd")
	}
	if !cdInputNeedsPWDSync("cd -\r", "-", "/tmp") {
		t.Fatal("cd - should need pwd")
	}
}
