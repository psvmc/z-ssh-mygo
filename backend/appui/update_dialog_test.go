package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUpdateActionsOnlyForNewRelease(t *testing.T) {
	m := newUpdateModel()
	a := &App{UpdateDialog: ui.NewSignal(true), updateModel: m}
	tt := ui.NewTester(func() { updateConfirmDialog(a) }, 900, 560)
	defer tt.Close()
	check := func(want bool, status string) {
		t.Helper()
		tt.Frame()
		for _, label := range []string{"跳过该版本", "稍后", "立即更新", "新版说明"} {
			if tt.HasExactText(label) != want {
				t.Fatalf("%s visibility should be %t: %v", label, want, tt.Texts())
			}
		}
		if status != "" && !tt.HasExactText(status) {
			t.Fatalf("missing %s: %v", status, tt.Texts())
		}
	}
	r := updateResult{Enabled: true, Available: true, CurrentVersion: "1.16.8", LatestVersion: "1.16.9", Notes: "新版说明"}
	m.result.Set(r)
	check(true, "")
	m.checking.Set(true)
	check(false, "正在检查更新…")
	m.checking.Set(false)
	m.errored.Set("网络异常")
	check(false, "检查更新失败：网络异常")
	m.errored.Set("")
	r.Available = false
	r.Skipped = true
	m.result.Set(r)
	check(false, "已跳过版本 v1.16.9，当前版本 v1.16.8")
	r.Skipped = false
	r.LatestVersion = r.CurrentVersion
	m.result.Set(r)
	check(false, "当前已是最新版本 v1.16.8")
	r.Enabled = false
	m.result.Set(r)
	check(false, "当前构建未启用自动更新。")
}
