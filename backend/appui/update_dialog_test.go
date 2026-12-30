package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"z-ssh-mygo/backend/internal/models"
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

func TestUpdateProgressHelpers(t *testing.T) {
	if got := updatePercent(models.UpdateDownloadProgress{Stage: "downloading", Written: 50, Total: 100}); got != 50 {
		t.Fatalf("percent = %d", got)
	}
	if got := updatePercent(models.UpdateDownloadProgress{Stage: "downloading", Written: 0, Total: 0}); got != 0 {
		t.Fatalf("unknown total percent = %d", got)
	}
	if got := updatePercent(models.UpdateDownloadProgress{Stage: "verifying", Written: 10, Total: 100}); got != 100 {
		t.Fatalf("verifying percent = %d", got)
	}
	if !updateIndeterminate(models.UpdateDownloadProgress{Stage: "downloading"}) {
		t.Fatal("downloading with unknown total should be indeterminate")
	}
	if updateIndeterminate(models.UpdateDownloadProgress{Stage: "downloading", Total: 10}) {
		t.Fatal("downloading with total should be determinate")
	}
	if got := updateStageText("preparing"); got != "准备下载…" {
		t.Fatalf("stage text = %q", got)
	}
	if got := formatUpdateBytes(1536); got != "1.5 KB" {
		t.Fatalf("bytes = %q", got)
	}
	if got := formatUpdateRate(1024 * 1024); got != "1.0 MB/s" {
		t.Fatalf("rate = %q", got)
	}
	if got := updateDetailText(models.UpdateDownloadProgress{Stage: "launching"}); got != "下载完成，即将替换应用并重启" {
		t.Fatalf("launching detail = %q", got)
	}
}

func TestUpdateProgressDialog(t *testing.T) {
	m := newUpdateModel()
	a := &App{UpdateDialog: ui.NewSignal(false), updateModel: m}
	tt := ui.NewTester(func() { updateProgressDialog(a) }, 900, 560)
	defer tt.Close()
	m.updateOpen.Set(true)
	m.progress.Set(models.UpdateDownloadProgress{Active: true, Stage: "downloading", Written: 1024 * 1024, Total: 4 * 1024 * 1024, Rate: 512 * 1024})
	tt.Frame()
	for _, want := range []string{"正在更新", "正在下载更新包…", "1.0 MB / 4.0 MB", "512.0 KB/s"} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q: %v", want, tt.Texts())
		}
	}
	m.progress.Set(models.UpdateDownloadProgress{Active: true, Stage: "verifying", Written: 4 * 1024 * 1024, Total: 4 * 1024 * 1024})
	tt.Frame()
	if !tt.HasExactText("正在校验安装包…") {
		t.Fatalf("missing verifying stage: %v", tt.Texts())
	}
	m.progress.Set(models.UpdateDownloadProgress{Active: true, Stage: "launching"})
	tt.Frame()
	for _, want := range []string{"正在安装并准备重启…", "下载完成，即将替换应用并重启"} {
		if !tt.HasExactText(want) {
			t.Fatalf("missing %q: %v", want, tt.Texts())
		}
	}
	// 更新进行中不允许关闭进度弹窗。
	m.updateBusy = true
	m.updateOpen.Set(false)
	tt.Frame()
	if !m.updateOpen.Peek() {
		t.Fatal("progress dialog should stay open while updating")
	}
	m.updateBusy = false
	m.updateOpen.Set(false)
	tt.Frame()
	if m.updateOpen.Peek() {
		t.Fatal("progress dialog did not close")
	}
}
