package appui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestFileTaskDialog(t *testing.T) {
	tab := newTerminalTab("tab", 1, "demo", "", "/", nil)
	active := &fileTask{name: "下载", total: 12, progress: ui.NewSignal(taskProgress{processed: 5, current: "/data/" + strings.Repeat("backup/", 20) + "file.zip"}), finished: ui.NewSignal(false)}
	failed := &fileTask{name: "上传", total: 4, progress: ui.NewSignal(taskProgress{processed: 4, failed: 1}), finished: ui.NewSignal(true), failures: []string{"report.csv  权限不足"}}
	tab.Tasks.Set([]*fileTask{active, failed})
	tab.TaskOpen.Set(true)
	tt := ui.NewTester(tab.taskDialog, 900, 560)
	defer tt.Close()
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
	active.progress.Set(taskProgress{processed: 5, current: "file.zip", written: 1024, totalBytes: 4096, rate: 1024})
	tt.Frame()
	if !tt.HasText("1.0 KB/s") || !tt.HasText("预计剩余 3s") {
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

func TestFileTaskSizing(t *testing.T) {
	tab := newTerminalTab("tab", 1, "demo", "", "/", nil)
	tab.TaskOpen.Set(true)
	tt := ui.NewTester(tab.taskDialog, 820, 570)
	defer tt.Close()
	var tasks []*fileTask
	for i := 0; i <= 9; i++ {
		tab.Tasks.Set(tasks)
		tt.Frame()
		tt.Frame()
		box, ok := tt.Find("文件任务窗口")
		if !ok || box.W != 640 || box.H > 490 || (i <= 1 && box.H > 300) || box.H < 180 {
			t.Fatal(i, box)
		}
		if i > 0 {
			if btn, ok := tt.Find("清除已完成"); !ok || btn.Y+btn.H > box.Y+box.H {
				t.Fatal(i, box, btn)
			}
		}
		tasks = append(tasks, &fileTask{name: "下载", total: 12, progress: ui.NewSignal(taskProgress{processed: 5, current: "/home/releases/compose/docker-compose.yml"}), finished: ui.NewSignal(false)})
	}
}

func TestUploadDialogWidthAfterClear(t *testing.T) {
	for _, width := range []float32{900, 560} {
		tab := newTerminalTab("tab", 1, "demo", "", "/", nil)
		task := &fileTask{name: "上传", total: 1, progress: ui.NewSignal(taskProgress{current: "demo.zip"}), finished: ui.NewSignal(false)}
		tab.Tasks.Set([]*fileTask{task})
		tab.TaskOpen.Set(true)
		tt := ui.NewTester(tab.taskDialog, width, 560)
		defer tt.Close()
		initial, ok := tt.Find("文件任务窗口")
		if !ok || initial.W > width {
			t.Fatal(initial)
		}
		task.progress.Set(taskProgress{processed: 1})
		task.finished.Set(true)
		tt.Frame()
		if err := tt.Click("清除已完成"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		empty, ok := tt.Find("文件任务窗口")
		if !ok || !tt.HasExactText("暂无文件任务") || empty.W != initial.W || empty.X != initial.X {
			t.Fatalf("upload %v, empty %v", initial, empty)
		}
	}
}

func TestBatchFileDialogSizing(t *testing.T) {
	a := newTestApp(t)
	for _, id := range []string{"file-batch-download", "file-batch-delete"} {
		for _, n := range []int{0, 1, 16} {
			tab := newTerminalTab("tab", 1, "demo", "", "/", nil)
			files := make([]FileItem, n)
			for i := range files {
				files[i] = FileItem{Name: fmt.Sprintf("选项%d", i), Path: fmt.Sprintf("/opt/%d", i)}
			}
			tab.Files.Set(files)
			tt := ui.NewTester(func() {
				ui.Dialog(ui.NewSignal(true), func(panel ui.Element) { panel.Label("批量操作窗口"); tab.batchDialog(a, id, panel) })
			}, 640, 480)
			tt.Frame()
			box, ok := tt.Find("批量操作窗口")
			if !ok || box.W > 640 || box.H > 445 || n < 2 && box.H > 300 {
				t.Fatal(box)
			}
			if btn, ok := tt.Find("取消"); !ok || btn.Y+btn.H > box.Y+box.H {
				t.Fatal(id, n, box, btn, tt.Texts())
			}
			if n == 1 {
				if row, ok := tt.Find("选项0"); !ok || row.Y+row.H > box.Y+box.H-50 {
					t.Fatal(id, n, box, row)
				}
			}
			tt.Close()
		}
	}
}
