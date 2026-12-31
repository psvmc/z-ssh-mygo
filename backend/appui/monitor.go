package appui

import (
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

// serverMonitorDialog 在三个分页间共享同一份监控快照。
func serverMonitorDialog(app *App, t *TerminalTab, panel ui.Element) {
	tab := ui.NewSignal(0)
	data := ui.NewSignal[*terminal.SystemStats](nil)
	loading := ui.NewSignal(true)
	sid := t.SessionID
	var timer *time.Timer
	var closed, running bool
	stamp := ui.NewSignal("刷新中…")
	ui.OnCleanup(func() {
		closed = true
		if timer != nil {
			timer.Stop()
		}
	})
	var load func()
	load = func() {
		if closed || running || sid != t.SessionID {
			return
		}
		if timer != nil {
			timer.Stop()
		}
		running = true
		started := time.Now()
		stamp.Set("刷新中…")
		go func() {
			var resp struct{ Data *terminal.SystemStats }
			err := app.Client.Get(withQuery("/api/ssh/monitor", map[string]string{"session_id": sid}), &resp)
			app.schedule(func() {
				running = false
				if closed || sid != t.SessionID {
					return
				}
				loading.Set(false)
				if err == nil {
					data.Set(resp.Data)
					stamp.Set("每 5 秒刷新 · " + time.Now().Format("15:04:05"))
				} else {
					stamp.Set(err.Error())
				}
				delay := 5*time.Second - time.Since(started)
				if delay <= 0 {
					delay = 5 * time.Second
				}
				timer = time.AfterFunc(delay, func() { app.schedule(load) })
			})
		}()
	}
	dialogFrameSwitchTool(panel, toolByID("monitor").Title, tab, []string{"总览", "内存占用排行", "CPU 占用排行"}, func() {
		moduleActions(func() {
			drawerGlyph(iconClockSVG, 15, colTextMuted)
			ui.Text(stamp).Style(s.Of(subtleSt, s.SingleLine(true), s.MinWidth(0), s.Grow(1))).Tooltip(stamp)

			dlgDefaultButton("刷新", load).Disabled(func() bool { return stamp.Get() == "刷新中…" })
		})
		ui.Dynamic(func() {
			if loading.Get() {
				dlgEmpty("正在读取服务器资源…")
				return
			}
			d := data.Get()
			if d == nil {
				dlgEmpty("暂未获取监控数据，请稍后刷新")
				return
			}
			monitorContent(d, tab.Get())
		})
	}, nil)
	openLoad(load)
}

func monitorContent(d *terminal.SystemStats, tab int) {
	switch tab {
	case 0:
		monitorOverview(d)
	case 1:
		monitorRanking(d.TopMemoryProcesses, true)
	case 2:
		monitorRanking(d.TopCPUProcesses, false)
	}
}

func monitorSize(mb int64) string { return formatSize(mb << 20) }

func usageColor(pct float64, normal s.Color) s.Color {
	switch {
	case pct >= 90:
		return colDangerText
	case pct >= 70:
		return colWarningText
	}
	return normal
}

func usageTrack(pct float64, color s.Color) {
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(colBorder), s.Overflow(s.Clip))).Children(func() {
		if pct > 0 {
			ui.Box().Style(s.Of(s.Width(s.Percent(float32(min(pct, 100)))), s.Height(6), s.Radius(3), s.Background(color)))
		}
	})
}

func monitorMetric(title, glyph, detail string, pct float64, normal s.Color) {
	color := usageColor(pct, normal)
	ui.Column().Style(s.Of(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Gap(9), s.Padding(14, 16), s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSidebar), s.Radius(10))).Children(func() {
		ui.Row().Style(s.Of(s.Gap(7), s.Align(s.Center))).Children(func() {
			icon(glyph, 16, color)
			ui.Text(title).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText)))
		})
		ui.Text(fmt.Sprintf("%.1f%%", pct)).Style(s.Of(s.FontSize(26), s.FontWeight(s.Bold), s.TextColor(usageColor(pct, colText))))
		usageTrack(pct, color)
		ui.Text(detail).Style(s.Of(subtleSt, s.Width(s.Fill), s.SingleLine(true))).Tooltip(detail)
	})
}

func monitorHeading(title string, count int) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
		ui.Text(title).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText)))
		dlgTag(strconv.Itoa(count), colTextMuted, colMuted)
	})
}

func monitorOverview(d *terminal.SystemStats) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Shrink(0))).Children(func() {
		cpuDetail := "暂无进程数据"
		if len(d.TopCPUProcesses) > 0 {
			cpuDetail = "占用最高 · " + d.TopCPUProcesses[0].Name
		}
		monitorMetric("CPU 使用率", "cpu", cpuDetail, d.CPU.UsagePercent, colAccent)
		mem := d.Memory
		monitorMetric("内存使用率", "data-analysis", "已用 "+monitorSize(mem.UsedMB)+" / "+monitorSize(mem.TotalMB)+" · 空闲 "+monitorSize(mem.FreeMB), mem.UsagePercent, colInfoText)
		if len(d.Disks) > 0 {
			peak := d.Disks[0]
			for _, disk := range d.Disks[1:] {
				if disk.UsagePercent > peak.UsagePercent {
					peak = disk
				}
			}
			monitorMetric("最高磁盘使用率", "coin", "挂载点 · "+peak.MountedOn, peak.UsagePercent, colPurpleText)
		}
	})
	monitorHeading("磁盘分区", len(d.Disks))
	if len(d.Disks) == 0 {
		dlgEmpty("暂无磁盘数据")
		return
	}
	dlgTableWrap(func() {
		dialogTable(d.Disks, func(v terminal.DiskStats) string { return v.MountedOn + "\x00" + v.Filesystem }, []ui.TableColumn{
			{Title: "挂载点", MinWidth: 100}, {Title: "文件系统", MinWidth: 120},
			{Title: "已用 / 总容量", Width: 176, Align: s.End}, {Title: "可用", Width: 104, Align: s.End}, {Title: "使用率", Width: 180},
		}, func(v terminal.DiskStats, col int) {
			switch col {
			case 0:
				monitorText(v.MountedOn, colText)
			case 1:
				monitorText(v.Filesystem, colTextMuted)
			case 2:
				monitorText(monitorSize(v.UsedMB)+" / "+monitorSize(v.SizeMB), colText)
			case 3:
				monitorText(monitorSize(v.AvailMB), colText)
			case 4:
				fg := usageColor(v.UsagePercent, colAccent)
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
					ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() { usageTrack(v.UsagePercent, fg) })
					ui.Text(fmt.Sprintf("%.1f%%", v.UsagePercent)).Style(s.Of(s.Width(54), s.FontSize(12), s.TextAlign(s.End), s.TextColor(usageColor(v.UsagePercent, colText))))
				})
			}
		}).Label("磁盘使用情况")
	})
}

func monitorText(value string, fg s.Color) {
	ui.Text(value).Style(s.Of(s.FontSize(13), s.TextColor(fg), s.SingleLine(true), s.MinWidth(0))).Tooltip(value)
}

func monitorRanking(processes []terminal.ProcessStats, memory bool) {
	title, metric := "CPU 占用排行", "CPU 占用"
	if memory {
		title, metric = "内存占用排行", "内存占用"
		monitorHeading(title, len(processes))
	}
	if len(processes) == 0 {
		dlgEmpty("暂无进程数据")
		return
	}
	type ranked struct {
		rank int
		terminal.ProcessStats
	}
	rows := make([]ranked, len(processes))
	for i, p := range processes {
		rows[i] = ranked{i + 1, p}
	}
	dlgTableWrap(func() {
		dialogTable(rows, func(p ranked) string { return strconv.Itoa(p.rank) }, []ui.TableColumn{
			{Title: "排名", Width: 64, Align: s.Center}, {Title: "进程", Width: 164}, {Title: "启动命令", MinWidth: 160}, {Title: metric, Width: 156, Align: s.End}, {Title: "操作", Width: 112, Align: s.Center},
		}, func(p ranked, col int) {
			switch col {
			case 0:
				if p.rank <= 3 {
					dlgTag(strconv.Itoa(p.rank), buttonColors[btnSuccess].text, colAccentSoft)
				} else {
					ui.Text(strconv.Itoa(p.rank)).Style(subtleSt)
				}
			case 1:
				monitorText(p.Name, colText)
			case 2:
				if p.Command == "" {
					ui.Text("—").Style(subtleSt)
				} else {
					monitorText(p.Command, colTextMuted)
				}
			case 3:
				value, fg := fmt.Sprintf("%.1f%%", p.CPUPercent), buttonColors[btnSuccess].text
				if memory {
					value, fg = formatSize(int64(p.MemoryMB*1024*1024)), colInfoText
				}
				ui.Text(value).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(fg)))
			case 4:
				if p.Command != "" {
					listButton("复制命令", btnInfo, func() { ui.Current().WriteClipboard(p.Command); toast("已复制") })
				}
			}
		}).Label(title + "列表")
	})
}
