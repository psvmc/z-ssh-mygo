package appui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

func memoryTestResult() terminal.MemoryDiagnoseResult {
	return terminal.MemoryDiagnoseResult{
		Overview: terminal.MemoryOverview{TotalMB: 15920, UsedMB: 12420, FreeMB: 1120, AvailableMB: 2380,
			BuffCacheMB: 2380, UsagePercent: 78.0, SwapTotalMB: 4096, SwapUsedMB: 2048, SwapPercent: 50.0},
		Swappiness: 60,
		OOMEvents: []terminal.OOMEvent{
			{Time: "Dec 30 01:02:03", Process: "java", PID: 1234, Detail: "Out of memory: Killed process 1234 (java)"},
		},
		Swaps: []terminal.SwapEntry{{Filename: "/dev/sda2", Type: "partition", SizeMB: 4096, UsedMB: 2048, Priority: -2}},
		TopMemory: []terminal.ProcessStats{
			{Name: "java", ExePath: "/usr/lib/jvm/java-17/bin/java", MemoryMB: 2048, MemoryPercent: 12.9},
			{Name: "mysqld", ExePath: "/usr/sbin/mysqld", MemoryMB: 1024.5, MemoryPercent: 6.4},
		},
		RawFree:   "Mem: 15920 12420 1120 120 2380 2380",
		RawSwapon: "/dev/sda2 partition 4096 2048 -2",
		RawOOM:    "Out of memory: Killed process 1234 (java)",
	}
}

func TestMemoryFormatting(t *testing.T) {
	if got := memoryFormatMB(2380); got != "2.32 GB" {
		t.Fatal(got)
	}
	if got := memoryFormatMB(120.4); got != "120 MB" {
		t.Fatal(got)
	}
	if got := memoryFormatMB(50.5); got != "50.5 MB" {
		t.Fatal(got)
	}
	if memoryFormatMB(-5) != "0.0 MB" {
		t.Fatal(memoryFormatMB(-5))
	}
	if memoryFormatPct(78) != "78.0%" {
		t.Fatal(memoryFormatPct(78))
	}
	if memoryClampPct(120) != 100 || memoryClampPct(-3) != 0 || memoryClampPct(42) != 42 {
		t.Fatal("clamp")
	}
	if memoryProgressColor(95) != colDangerText || memoryProgressColor(80) != colWarningText || memoryProgressColor(40) != colAccent {
		t.Fatal("progress colors")
	}
}

func TestMemoryDiagnoseDialog(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("m", 1, "demo", "sess", "/", nil)
	show := ui.NewTester(func() {
		a.post = ui.Current().Post
		applyTheme(ui.Current(), "light")
		ui.Column().Style(rootCol).Children(func() {
			ui.Dialog(ui.NewSignal(true), func(panel ui.Element) {
				memoryDiagnoseDialogWith(a, tab, panel, func() (terminal.MemoryDiagnoseResult, error) {
					return memoryTestResult(), nil
				})
			})
		})
	}, 1280, 720)
	wait := func(text string) {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
			show.Frame()
			if show.HasExactText(text) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal(text, show.Texts())
	}
	wait("内存使用率")
	for _, want := range []string{"78.0%", "2.32 GB", "50.0%", "60", "OOM 事件", "清理缓存", "Swap 操作", "关闭"} {
		if !show.HasExactText(want) && !show.HasText(want) {
			t.Fatal(want, show.Texts())
		}
	}
	// OOM 分页默认内容
	if !show.HasExactText("java") || !show.HasExactText("1234") {
		t.Fatal(show.Texts())
	}
	// 切到 Swap 明细
	if err := show.Click("Swap 明细"); err != nil {
		t.Fatal(err, show.Texts())
	}
	wait("/dev/sda2")
	if !show.HasExactText("partition") || !show.HasExactText("4.00 GB") {
		t.Fatal(show.Texts())
	}
	// 切到内存占用 Top 10
	if err := show.Click("内存占用 Top 10"); err != nil {
		t.Fatal(err, show.Texts())
	}
	wait("mysqld")
	if !show.HasExactText("12.9%") || !show.HasExactText("/usr/sbin/mysqld") {
		t.Fatal(show.Texts())
	}
	// 切到原始数据
	if err := show.Click("原始数据"); err != nil {
		t.Fatal(err, show.Texts())
	}
	wait("free -m")
	if !show.HasExactText("swapon -s") || !show.HasExactText("dmesg / journalctl OOM") {
		t.Fatal(show.Texts())
	}
}

func TestMemoryDiagnoseFailure(t *testing.T) {
	a := newTestApp(t)
	tab := newTerminalTab("m", 1, "demo", "sess", "/", nil)
	show := ui.NewTester(func() {
		a.post = ui.Current().Post
		ui.Column().Style(rootCol).Children(func() {
			ui.Dialog(ui.NewSignal(true), func(panel ui.Element) {
				memoryDiagnoseDialogWith(a, tab, panel, func() (terminal.MemoryDiagnoseResult, error) {
					return terminal.MemoryDiagnoseResult{}, errTestNetwork
				})
			})
		})
	}, 1280, 720)
	wait := func(text string) {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
			show.Frame()
			if show.HasText(text) {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal(text, show.Texts())
	}
	wait("读取内存诊断失败")
	if err := show.Click("重试"); err != nil {
		t.Fatal(err, show.Texts())
	}
}

var errTestNetwork = testError("模拟网络错误")

type testError string

func (e testError) Error() string { return string(e) }
