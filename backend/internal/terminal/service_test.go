package terminal

import "testing"

func TestParseSystemctlListUnitsPlain(t *testing.T) {
	out := "nginx.service loaded active running A high performance web server\nsystemd-logind.service loaded active running User Login Management\n"
	items := parseSystemctlListUnitsPlain(out)
	if len(items) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(items))
	}
	if items[0].Unit != "nginx.service" || items[0].Active != "active" || items[0].Sub != "running" {
		t.Fatalf("unexpected first entry: %+v", items[0])
	}
	if items[1].Unit != "systemd-logind.service" {
		t.Fatalf("unexpected second entry: %+v", items[1])
	}
}

func TestParseSystemctlListUnitsJSON(t *testing.T) {
	out := `[{"unit":"docker.service","load":"loaded","active":"active","sub":"running","description":"Docker"}]`
	items := parseSystemctlListUnitsJSON(out)
	if len(items) != 1 || items[0].Unit != "docker.service" {
		t.Fatalf("unexpected json parse: %+v", items)
	}
}

func TestIsSystemBuiltinService(t *testing.T) {
	tests := []struct {
		unit string
		path string
		want bool
	}{
		{"nginx.service", "/usr/lib/systemd/system/nginx.service", false},
		{"systemd-logind.service", "/usr/lib/systemd/system/systemd-logind.service", true},
		{"myapp.service", "/etc/systemd/system/myapp.service", false},
		{"getty@tty1.service", "/usr/lib/systemd/system/getty@.service", true},
		{"docker.service", "/usr/lib/systemd/system/docker.service", false},
	}
	for _, tt := range tests {
		got := isSystemBuiltinService(tt.unit, tt.path)
		if got != tt.want {
			t.Fatalf("isSystemBuiltinService(%q, %q) = %v, want %v", tt.unit, tt.path, got, tt.want)
		}
	}
}

func TestParseSystemctlFragmentPaths(t *testing.T) {
	out := "Id=nginx.service\nFragmentPath=/usr/lib/systemd/system/nginx.service\n\nId=docker.service\nFragmentPath=/usr/lib/systemd/system/docker.service\n"
	paths := parseSystemctlFragmentPaths(out)
	if paths["nginx.service"] != "/usr/lib/systemd/system/nginx.service" {
		t.Fatalf("unexpected paths: %+v", paths)
	}
}
