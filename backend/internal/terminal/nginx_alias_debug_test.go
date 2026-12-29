package terminal

import "testing"

func TestNginxAliasRegex(t *testing.T) {
	line := "        alias /data/srv/dev/xhzy/shared/uploads/;"
	m := nginxAliasRe.FindStringSubmatch(line)
	if len(m) != 2 {
		t.Fatalf("alias regex no match: %#v", m)
	}
	t.Logf("matched: %q", m[1])
}
