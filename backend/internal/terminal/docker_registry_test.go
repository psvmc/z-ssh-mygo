package terminal

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestParseDockerInfoMirrors(t *testing.T) {
	out := " Server Version: 24.0.5\n" +
		" Registry Mirrors:\n" +
		"  https://mirror1.example.com/\n" +
		"  https://mirror2.example.com/\n" +
		" Live Restore Enabled: false\n"
	got := parseDockerInfoMirrors(out)
	want := []string{"https://mirror1.example.com/", "https://mirror2.example.com/"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseDockerInfoMirrors() = %v, want %v", got, want)
	}
	if got := parseDockerInfoMirrors(" Server Version: 24.0.5\n"); len(got) != 0 {
		t.Fatalf("expected no mirrors, got %v", got)
	}
}

func TestParseSystemdMirrorFlags(t *testing.T) {
	out := "ExecStart=/usr/bin/dockerd --registry-mirror=https://a.example.com --registry-mirror 'https://b.example.com'\n"
	got := parseSystemdMirrorFlags(out)
	want := []string{"https://a.example.com", "https://b.example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseSystemdMirrorFlags() = %v, want %v", got, want)
	}
}

func TestNormalizeDockerMirrors(t *testing.T) {
	got, err := normalizeDockerMirrors([]string{
		" https://mirror1.example.com/ ",
		"",
		"https://mirror1.example.com/",
		"http://192.168.1.10:5000",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{"https://mirror1.example.com/", "http://192.168.1.10:5000"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizeDockerMirrors() = %v, want %v", got, want)
	}
	for _, bad := range []string{"mirror.example.com", "https://a.com; rm -rf /", "ftp://a.com", "https://a.com/$(id)"} {
		if _, err := normalizeDockerMirrors([]string{bad}); err == nil {
			t.Fatalf("normalizeDockerMirrors should reject %q", bad)
		}
	}
}

func TestBuildDockerDaemonJSON(t *testing.T) {
	existing := `{
  "data-root": "/data/docker",
  "log-driver": "json-file",
  "registry-mirrors": ["https://old.example.com"]
}`
	out, err := buildDockerDaemonJSON(existing, []string{"https://new.example.com/"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var doc map[string]interface{}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("output is not valid json: %v\n%s", err, out)
	}
	if doc["data-root"] != "/data/docker" || doc["log-driver"] != "json-file" {
		t.Fatalf("other keys not preserved: %v", doc)
	}
	mirrors, _ := doc["registry-mirrors"].([]interface{})
	if len(mirrors) != 1 || mirrors[0] != "https://new.example.com/" {
		t.Fatalf("unexpected registry-mirrors: %v", doc["registry-mirrors"])
	}

	// 清空镜像源应移除该字段
	cleared, err := buildDockerDaemonJSON(out, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var clearedDoc map[string]interface{}
	_ = json.Unmarshal([]byte(cleared), &clearedDoc)
	if _, ok := clearedDoc["registry-mirrors"]; ok {
		t.Fatalf("registry-mirrors should be removed when empty: %v", clearedDoc)
	}

	// 空配置生成新文件
	fresh, err := buildDockerDaemonJSON("", []string{"https://m.example.com"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if fresh != "{\n  \"registry-mirrors\": [\n    \"https://m.example.com\"\n  ]\n}\n" {
		t.Fatalf("unexpected fresh json: %q", fresh)
	}

	// 非法 JSON 应报错，避免覆盖
	if _, err := buildDockerDaemonJSON("{bad", []string{"https://m.example.com"}); err == nil {
		t.Fatal("buildDockerDaemonJSON should reject invalid existing json")
	}
}

func TestBuildDockerRestartMessage(t *testing.T) {
	if got := buildDockerRestartMessage(nil); !strings.Contains(got, "未能获取") {
		t.Fatalf("unexpected nil report message: %s", got)
	}
	empty := buildDockerRestartMessage(&DockerRestartReport{SnapshotAvailable: true, DaemonReady: true})
	if !strings.Contains(empty, "无运行中的容器") {
		t.Fatalf("unexpected empty report message: %s", empty)
	}
	notReady := buildDockerRestartMessage(&DockerRestartReport{SnapshotAvailable: true})
	if !strings.Contains(notReady, "守护进程未在预期时间内就绪") {
		t.Fatalf("unexpected not-ready message: %s", notReady)
	}
	auto := buildDockerRestartMessage(&DockerRestartReport{
		SnapshotAvailable: true,
		DaemonReady:       true,
		PreviouslyRunning: []string{"app (abc123)"},
		AlreadyRunning:    []string{"app (abc123)"},
	})
	if !strings.Contains(auto, "均已随 Docker 自动恢复") {
		t.Fatalf("unexpected auto-restored message: %s", auto)
	}
	restored := buildDockerRestartMessage(&DockerRestartReport{
		SnapshotAvailable: true,
		DaemonReady:       true,
		PreviouslyRunning: []string{"a (1)", "b (2)"},
		AlreadyRunning:    []string{"a (1)"},
		Restored:          []string{"b (2)"},
	})
	if !strings.Contains(restored, "已自动拉起 1 个") {
		t.Fatalf("unexpected restored message: %s", restored)
	}
	failed := buildDockerRestartMessage(&DockerRestartReport{
		SnapshotAvailable: true,
		DaemonReady:       true,
		PreviouslyRunning: []string{"a (1)"},
		Failed:            []string{"a (1)"},
	})
	if !strings.Contains(failed, "拉起失败 1 个") || !strings.Contains(failed, "a (1)") {
		t.Fatalf("unexpected failed message: %s", failed)
	}
}

func TestNormalizeMirrorTestImage(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "library/hello-world:latest", false},
		{"hello-world:latest", "library/hello-world:latest", false},
		{"alpine", "library/alpine:latest", false},
		{"library/nginx:1.27", "library/nginx:1.27", false},
		{"bitnami/redis:7", "bitnami/redis:7", false},
		{"myorg/app", "myorg/app:latest", false},
		{"bad image", "", true},
		{"foo;rm -rf /", "", true},
		{"../etc/passwd", "", true},
	}
	for _, tt := range tests {
		got, err := normalizeMirrorTestImage(tt.in)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Fatalf("normalizeMirrorTestImage(%q) = (%q, %v), want (%q, err=%v)", tt.in, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestBuildMirrorPullImage(t *testing.T) {
	tests := []struct {
		name       string
		mirror     string
		image      string
		wantPull   string
		wantMirror string
		wantErr    bool
	}{
		{"default image and trailing slash", "https://docker.1ms.run/", "", "docker.1ms.run/library/hello-world:latest", "https://docker.1ms.run", false},
		{"custom image tag", "https://docker.m.daocloud.io", "alpine:3.19", "docker.m.daocloud.io/library/alpine:3.19", "https://docker.m.daocloud.io", false},
		{"mirror with path prefix", "https://example.com/docker/", "nginx", "example.com/docker/library/nginx:latest", "https://example.com/docker", false},
		{"mirror with port and namespace repo", "http://192.168.1.10:5000", "bitnami/redis:7", "192.168.1.10:5000/bitnami/redis:7", "http://192.168.1.10:5000", false},
		{"invalid scheme", "ftp://example.com", "alpine", "", "", true},
		{"empty mirror", "  ", "alpine", "", "", true},
		{"invalid image", "https://example.com", "bad image;id", "", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gotPull, gotMirror, err := buildMirrorPullImage(tt.mirror, tt.image)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, tt.wantErr)
			}
			if gotPull != tt.wantPull || gotMirror != tt.wantMirror {
				t.Fatalf("got (%q, %q), want (%q, %q)", gotPull, gotMirror, tt.wantPull, tt.wantMirror)
			}
		})
	}
}

func TestSplitRunningContainers(t *testing.T) {
	before := []dockerContainerRef{
		{ID: "aaa", Name: "web"},
		{ID: "bbb", Name: "db"},
		{ID: "ccc", Name: "cache"},
	}
	after := []dockerContainerRef{
		{ID: "aaa", Name: "web"},
		{ID: "ddd", Name: "new"},
	}
	already, pending := splitRunningContainers(before, after)
	if len(already) != 1 || already[0].ID != "aaa" {
		t.Fatalf("unexpected already: %+v", already)
	}
	if len(pending) != 2 || pending[0].ID != "bbb" || pending[1].ID != "ccc" {
		t.Fatalf("unexpected pending: %+v", pending)
	}
}
