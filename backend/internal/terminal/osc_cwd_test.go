package terminal

import (
	"bytes"
	"strings"
	"testing"
)

func TestConsumeOscCwd(t *testing.T) {
	t.Run("strip simple and file uri forms", func(t *testing.T) {
		in := []byte("before\x1b]7;/var/log\x07mid\x1b]7;file://myhost/home/user/app%20dir\x1b\\after")
		clean, remain, paths := consumeOscCwd(nil, in)
		if string(clean) != "beforemidafter" {
			t.Fatalf("clean = %q, want %q", string(clean), "beforemidafter")
		}
		if len(remain) != 0 {
			t.Fatalf("remain = %q, want empty", string(remain))
		}
		if len(paths) != 2 || paths[0] != "/var/log" || paths[1] != "/home/user/app dir" {
			t.Fatalf("unexpected paths: %+v", paths)
		}
	})

	t.Run("cross chunk sequence split at various positions", func(t *testing.T) {
		full := "prompt$ \x1b]7;/opt/app/bin\x07next"
		for splitAt := 1; splitAt < len(full); splitAt++ {
			part1, part2 := full[:splitAt], full[splitAt:]
			c1, rem1, p1 := consumeOscCwd(nil, []byte(part1))
			c2, rem2, p2 := consumeOscCwd(rem1, []byte(part2))
			joined := string(c1) + string(c2)
			if joined != "prompt$ next" {
				t.Fatalf("splitAt=%d joined = %q, want %q (c1=%q c2=%q rem1=%q)", splitAt, joined, "prompt$ next", string(c1), string(c2), string(rem1))
			}
			_ = p1
			if len(rem2) != 0 {
				t.Fatalf("splitAt=%d leftover remain = %q", splitAt, string(rem2))
			}
			if p := lastOrEmpty(append(append([]string{}, p1...), p2...)); p != "/opt/app/bin" {
				t.Fatalf("splitAt=%d got cwd %q, want /opt/app/bin", splitAt, p)
			}
		}
	})

	t.Run("incomplete sequence only does not leak to terminal", func(t *testing.T) {
		clean, remain, _ := consumeOscCwd(nil, []byte("ok\x1b]7;/unfinished"))
		if string(clean) != "ok" || string(remain) != "\x1b]7;/unfinished" {
			t.Fatalf("clean=%q remain=%q", string(clean), string(remain))
		}
	})

	t.Run("normal ansi and partial non osc esc passes immediately", func(t *testing.T) {
		in := []byte("\x1b[31mred\x1b[0m\x1b[?1049h")
		clean, remain, _ := consumeOscCwd(nil, in)
		if !bytes.Equal(clean, in) || len(remain) != 0 {
			t.Fatalf("ansi data altered: clean=%q remain=%q", string(clean), string(remain))
		}
	})
}

func TestParseOsc7Path(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"/tmp", "/tmp"},
		{"file://localhost/root", "/root"},
		{"file://host/%E4%B8%AD%E6%96%87", "/中文"},
		{"file://hostonly", ""},
		{"not-a-path", ""},
	}
	for _, tt := range tests {
		if got := parseOsc7Path(tt.in); got != tt.want {
			t.Fatalf("parseOsc7Path(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestLoginPromptSeparator(t *testing.T) {
	var stdin bytes.Buffer
	if err := writeShellCwdHook(&stdin); err != nil {
		t.Fatal(err)
	}
	// ECHO=0 时不会回显提交命令的换行。分隔符只属于初始化，不能装入每次执行的提示符钩子。
	line := stdin.String()
	const sep = "printf '\\r\\n'"
	if !strings.HasSuffix(line, "; "+sep+"; stty echo\n") || strings.Count(line, sep) != 1 || strings.Count(line, "\n") != 1 {
		t.Fatalf("expected a single line break between login prompts, command=%q", line)
	}
}

func TestShellCwdHookCommandFormat(t *testing.T) {
	if !strings.Contains(shellCwdHookCommand, `PROMPT_COMMAND='printf "\033]7;%s\007" "$PWD"'`) {
		t.Fatalf("hook command must inline printf OSC 7 in PROMPT_COMMAND, got: %s", shellCwdHookCommand)
	}
	if !strings.Contains(shellCwdHookCommand, "; stty echo") {
		t.Fatalf("hook command must restore stty echo at end, got: %s", shellCwdHookCommand)
	}
	if strings.ContainsAny(shellCwdHookCommand, "\x03") || strings.ContainsAny(shellCwdHookCommand, "\n\r") {
		t.Fatalf("hook command must not contain Ctrl+C or newlines: %q", shellCwdHookCommand)
	}
}

func lastOrEmpty(items []string) string {
	if len(items) == 0 {
		return ""
	}
	return items[len(items)-1]
}
