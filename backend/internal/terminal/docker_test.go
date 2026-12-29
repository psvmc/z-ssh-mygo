package terminal

import "testing"

func TestParseDockerServices(t *testing.T) {
	swarm := "abc123\tweb\tnginx:latest\t2/2\t*:80->80/tcp\n"
	containers := "111aaa\thost-app\talpine:3.19\tUp 2 hours\t0.0.0.0:8080->80/tcp\t2026-12-27 10:00:00 +0800 CST\n"
	got := parseDockerServices(swarm, containers)
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Kind != "swarm" || got[0].Status != "2/2" || got[0].Ports != "*:80->80/tcp" {
		t.Fatalf("unexpected swarm service: %+v", got[0])
	}
	if got[1].Kind != "container" || got[1].CreatedAt != "2026-12-27 10:00:00 +0800 CST" || got[1].Ports != "0.0.0.0:8080->80/tcp" {
		t.Fatalf("unexpected container service: %+v", got[1])
	}
	if len(parseDockerServices("", "")) != 0 {
		t.Fatalf("empty output should return empty slice")
	}
}

func TestParseDockerImages(t *testing.T) {
	tests := []struct {
		name    string
		out     string
		used    map[string]bool
		wantLen int
		wantUse bool
	}{
		{
			name:    "normal with used image",
			out:     "sha256:abcdef123456\tnginx\tlatest\t100MB\t2026-12-27 10:00:00 +0800 CST\n",
			used:    map[string]bool{"nginx:latest": true},
			wantLen: 1,
			wantUse: true,
		},
		{
			name:    "unused image",
			out:     "sha256:abcdef123456\tnginx\tlatest\t100MB\t2026-12-27 10:00:00 +0800 CST\n",
			used:    map[string]bool{"redis:7": true},
			wantLen: 1,
			wantUse: false,
		},
		{
			name:    "empty",
			out:     "",
			used:    map[string]bool{},
			wantLen: 0,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parseDockerImages(tt.out, tt.used)
			if len(got) != tt.wantLen {
				t.Fatalf("len = %d, want %d", len(got), tt.wantLen)
			}
			if tt.wantLen > 0 && got[0].InUse != tt.wantUse {
				t.Fatalf("InUse = %v, want %v", got[0].InUse, tt.wantUse)
			}
		})
	}
}
