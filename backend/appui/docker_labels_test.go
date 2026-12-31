package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDockerLabelFilters(t *testing.T) {
	a := newTestApp(t)
	a.dockerLabelFilter = "caddy"
	data := map[string]string{"Traefik.http.routers.web.rule": "Host(example.org)", "com.docker.compose.service": "web", "proxy": "TRAEFIK"}
	tt := ui.NewTester(func() {
		dialogWithClose(ui.NewSignal(true), func(p ui.Element) {
			a.dockerLabelsView(p, dockerService{Name: "web", Kind: "container"}, ui.NewSignalFunc(data, nil), ui.NewSignal(false), ui.NewSignal(""), func() {})
		})
	}, 800, 600)
	defer tt.Close()
	click := func(label, expected string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.HasExactText(expected) {
			t.Fatal(tt.Texts())
		}
	}
	if tt.HasExactText("caddy") || !tt.HasExactText("显示 3 / 3 个标签") {
		t.Fatal(tt.Texts())
	}
	click("traefik", "显示 2 / 3 个标签")
	if tt.HasExactText("com.docker.compose.service") {
		t.Fatal("unexpected compose label")
	}
	click("traefik", "显示 3 / 3 个标签")
	click("network", "没有匹配的标签")
	click("rule", "显示 1 / 3 个标签")
	if !tt.HasExactText("Traefik.http.routers.web.rule") || tt.HasExactText("compose") {
		t.Fatal(tt.Texts())
	}
	click("全部", "显示 3 / 3 个标签")
}

func TestDockerLabelFilterRestore(t *testing.T) {
	a := newTestApp(t)
	data := map[string]string{"com.docker.compose.project.working_dir": "/srv", "traefik.docker.network": "web", "server.port": "8080"}
	open := ui.NewSignal(true)
	tt := ui.NewTester(func() {
		dialogWithClose(open, func(p ui.Element) {
			a.dockerLabelsView(p, dockerService{Name: "demo"}, ui.NewSignalFunc(data, nil), ui.NewSignal(false), ui.NewSignal(""), func() {})
		})
	}, 800, 600)
	defer tt.Close()
	for _, word := range []string{"working_dir", "network", "port", "全部"} {
		if err := tt.Click(word); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		open.Set(false)
		tt.Frame()
		a.dockerLabelFilter = "stale"
		a.restoreLayoutAtStartup()
		open.Set(true)
		tt.Frame()
		expected := "显示 1 / 3 个标签"
		if word == "全部" {
			word = ""
			expected = "显示 3 / 3 个标签"
		}
		if a.dockerLabelFilter != word || !tt.HasExactText(expected) {
			t.Fatal(word, tt.Texts())
		}
	}
}
