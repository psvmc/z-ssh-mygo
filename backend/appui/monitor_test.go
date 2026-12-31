package appui

import (
	"github.com/egoist/mygo/ui"
	"strings"
	"testing"
	"z-ssh-mygo/backend/internal/terminal"
)

func TestMonitorPages(t *testing.T) {
	cmd := "worker --path=/" + strings.Repeat("long-directory/", 12)
	procs := []terminal.ProcessStats{{Name: "worker", Command: cmd, MemoryMB: 768, CPUPercent: 142.5}, {Name: "worker", Command: "worker --port 8000", MemoryMB: 512, CPUPercent: 31.2}}
	stats := &terminal.SystemStats{
		CPU:    terminal.CPUStats{UsagePercent: 34.5},
		Memory: terminal.MemoryStats{UsagePercent: 62.5, TotalMB: 8192, UsedMB: 5120, FreeMB: 3072},
		Disks: []terminal.DiskStats{
			{MountedOn: "/", Filesystem: "/dev/sda1", SizeMB: 102400, UsedMB: 35840, AvailMB: 66560, UsagePercent: 35},
			{MountedOn: "/data", Filesystem: "/dev/sdb1", SizeMB: 102400, UsedMB: 94208, AvailMB: 8192, UsagePercent: 92},
		},
		TopCPUProcesses: procs, TopMemoryProcesses: procs,
	}
	for _, w := range []float32{900, 1280} {
		tab := ui.NewSignal(0)
		tt := ui.NewTester(func() {
			dialogWithClose(ui.NewSignal(true), func(panel ui.Element) {
				dialogFrameSwitchTool(panel, toolByID("monitor").Title, tab, []string{"总览", "内存占用排行", "CPU 占用排行"}, func() {
					moduleActions(func() { dlgDefaultButton("刷新", func() {}) })
					ui.Dynamic(func() { monitorContent(stats, tab.Get()) })
				}, nil)
			})
		}, w, 560)
		for i, want := range []string{"34.5%", "768.0 MB", "142.5%"} {
			tab.Set(i)
			tt.Frame()
			if i == 2 {
				count := 0
				for _, label := range tt.Texts() {
					if label == "CPU 占用排行" {
						count++
					}
				}
				if count != 1 {
					t.Errorf("expected only the CPU tab title: %v", tt.Texts())
				}
			}
			if !tt.HasExactText(want) {
				t.Errorf("missing %s, %v", want, tt.Texts())
			}
			if i == 0 {
				if !tt.HasExactText("挂载点 · /data") || !tt.HasExactText("/dev/sda1") {
					t.Error(tt.Texts())
				}
			} else if err := tt.Click("复制命令"); err != nil || tt.Clipboard() != cmd {
				t.Errorf("copy: %v %s", err, tt.Clipboard())
			}
		}
	}
	for tab := 0; tab < 3; tab++ {
		tt := ui.NewTester(func() { monitorContent(&terminal.SystemStats{}, tab) }, 800, 400)
		if !tt.HasText("暂无") {
			t.Error(tt.Texts())
		}
	}
}
