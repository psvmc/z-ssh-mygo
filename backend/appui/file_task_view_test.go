package appui

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
)

func TestFileTaskDialog(t *testing.T) {
	tab := newTerminalTab("tab", 1, "demo", "", "/", nil)
	active := &fileTask{name: "下载", total: 12, progress: ui.NewSignal(taskProgress{processed: 5, current: "/data/" + strings.Repeat("backup/", 20) + "file.zip"}), finished: ui.NewSignal(false)}
	failed := &fileTask{name: "上传", total: 4, progress: ui.NewSignal(taskProgress{processed: 4, failed: 1}), finished: ui.NewSignal(true), failures: []string{"report.csv  权限不足"}}
	tab.Tasks.Set([]*fileTask{active, failed})
	tab.TaskOpen.Set(true)
	tt := ui.NewTester(tab.taskDialog, 900, 560)
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err, tt.Texts())
		}
		tt.Frame()
	}
	if !tt.HasExactText("已处理 5 / 12 项") || !tt.HasExactText("部分失败") {
		t.Fatal(tt.Texts())
	}
	click("查看失败详情")
	if !tt.HasText("权限不足") {
		t.Fatal(tt.Texts())
	}
	click("清除已完成")
	if len(tab.Tasks.Peek()) != 1 || tab.Tasks.Peek()[0] != active {
		t.Fatal("cleared active task")
	}
	click("关闭弹窗")
	if tab.TaskOpen.Peek() || active.stop.Load() {
		t.Fatal("closing should only hide progress")
	}
	tab.TaskOpen.Set(true)
	tt.Frame()
	click("停止后续任务")
	if !active.stop.Load() || !tt.HasExactText("正在停止") {
		t.Fatal(tt.Texts())
	}
	active.progress.Set(taskProgress{processed: 6})
	active.finished.Set(true)
	tt.Frame()
	if !tt.HasExactText("未处理 6 项") || !tt.HasExactText("已停止") {
		t.Fatal(tt.Texts())
	}
	click("清除已完成")
	if !tt.HasExactText("暂无文件任务") {
		t.Fatal(tt.Texts())
	}
}
