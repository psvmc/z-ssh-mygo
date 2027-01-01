package appui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type healthItem struct {
	Group  string `json:"group"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Value  string `json:"value"`
	Detail string `json:"detail"`
	Advice string `json:"advice"`
}

type healthHost struct {
	Hostname     string `json:"hostname"`
	OS           string `json:"os"`
	Kernel       string `json:"kernel"`
	Architecture string `json:"architecture"`
	Uptime       string `json:"uptime"`
	LoadAverage  string `json:"load_average"`
	Timezone     string `json:"timezone"`
	CPUCount     int    `json:"cpu_count"`
}

type healthSwap struct {
	Enabled bool    `json:"enabled"`
	TotalMB float64 `json:"total_mb"`
	UsedMB  float64 `json:"used_mb"`
	Percent float64 `json:"percent"`
}

type healthZombie struct {
	PID             int    `json:"pid"`
	PPID            int    `json:"ppid"`
	Name            string `json:"name"`
	ParentName      string `json:"parent_name"`
	ParentArgs      string `json:"parent_args"`
	ParentExe       string `json:"parent_exe"`
	ParentUnit      string `json:"parent_unit"`
	ParentContainer string `json:"parent_container"`
}

type healthResult struct {
	Host      healthHost     `json:"host"`
	Items     []healthItem   `json:"items"`
	Zombies   []healthZombie `json:"zombies"`
	Swap      *healthSwap    `json:"swap"`
	OK        int            `json:"ok"`
	Warn      int            `json:"warn"`
	Danger    int            `json:"danger"`
	CheckedAt string         `json:"checked_at"`
}

func healthCheckDialog(a *App, t *TerminalTab, panel ui.Element) {
	sid := t.SessionID
	result := ui.NewSignal(&healthResult{})
	loading := ui.NewSignal(true)
	failure := ui.NewSignal("")
	closed := false
	ui.OnCleanup(func() { closed = true })
	loadSeq := 0
	load := func() {
		if closed {
			return
		}
		loadSeq++
		gen := loadSeq
		loading.Set(true)
		failure.Set("")
		go func() {
			var resp struct {
				Data healthResult `json:"data"`
			}
			err := a.Client.Get(withQuery("/api/ssh/health-check", map[string]string{"session_id": sid}), &resp)
			a.schedule(func() {
				if closed || gen != loadSeq {
					return
				}
				loading.Set(false)
				if t.SessionID != sid {
					failure.Set("连接已变更，请重新打开主机体检")
					return
				}
				if err != nil {
					failure.Set(err.Error())
					return
				}
				result.Set(&resp.Data)
			})
		}()
	}
	toolDialogShell(panel, toolByID("health-check").Title, func() {
		healthCheckContent(a, sid, result, loading, failure, load, func(id string) { t.dialogOpen.Set(id) })
	}, nil)
	openLoad(load)
}

func healthCheckContent(a *App, sid string, result *ui.Signal[*healthResult], loading *ui.Signal[bool], failure *ui.Signal[string], load func(), openTool func(string)) {
	closed := false
	ui.OnCleanup(func() { closed = true })
	zombieOpen := ui.NewSignal(false)
	zombieBusy := ui.NewSignal(false)
	swapBusy := ui.NewSignal(false)
	runSwap := func(action string) {
		if swapBusy.Peek() {
			return
		}
		swapBusy.Set(true)
		req := map[string]any{"session_id": sid, "action": action}
		var retry func()
		retry = func() {
			swapBusy.Set(true)
			go func() {
				var resp map[string]any
				err := a.Client.Post("/api/ssh/memory/swap", req, &resp)
				a.schedule(func() {
					if closed {
						return
					}
					swapBusy.Set(false)
					if err != nil {
						sudoRetry(a, sid, err, retry)
						return
					}
					msg := MapString(resp, "message")
					if msg == "" {
						if action == "swapon" {
							msg = "已启用 Swap"
						} else {
							msg = "已关闭 Swap"
						}
					}
					toast(msg)
					load()
				})
			}()
		}
		retry()
	}
	runZombie := func(z healthZombie, action string) {
		if zombieBusy.Peek() {
			return
		}
		zombieBusy.Set(true)
		go func() {
			var resp struct {
				Message string `json:"message"`
			}
			body := map[string]any{
				"session_id": sid, "zombie_pid": z.PID, "parent_pid": z.PPID, "action": action,
			}
			err := a.Client.Post("/api/ssh/zombies/action", body, &resp)
			a.schedule(func() {
				zombieBusy.Set(false)
				if err != nil {
					toastError(err)
					return
				}
				msg := resp.Message
				if msg == "" {
					msg = "已处理僵尸进程"
				}
				toast(msg)
				zombieOpen.Set(false)
				load()
			})
		}()
	}
	confirmTerminate := func(z healthZombie) {
		parent := "未知进程"
		if z.ParentName != "" {
			parent = z.ParentName
		}
		msg := "僵尸进程无法直接结束，需要终止其父进程 " + parent + " 才能回收。"
		if z.ParentContainer != "" {
			msg += "\n所在容器：" + z.ParentContainer
		} else if z.ParentUnit != "" {
			msg += "\n所属服务单元：" + z.ParentUnit
		}
		msg += "\n\n结束父进程可能中断该进程提供的服务，确定继续吗？"
		confirmDialogWithGlyph(iconWarningSVG, btnDanger, ui.NewSignal(true), "结束父进程",
			msg, "结束父进程", func() { runZombie(z, "terminate") })
	}
	dlgToolbar(func() {
		ui.Dynamic(func() {
			r := result.Get()
			if loading.Get() {
				ui.Text("正在检查主机状态…").Style(subtleSt)
				return
			}
			if failure.Get() != "" {
				ui.Text("检查失败").Style(s.Of(s.FontSize(13), s.TextColor(colDangerText)))
				return
			}
			if r.Host.Hostname == "" {
				return
			}
			ui.Text("最近检查：" + r.CheckedAt).Style(subtleSt)
			if r.Danger > 0 {
				dlgTag(fmt.Sprintf("%d 项严重", r.Danger), colDangerText, colDangerSoft)
			}
			if r.Warn > 0 {
				dlgTag(fmt.Sprintf("%d 项警告", r.Warn), colWarningText, colWarningSoft)
			}
			if r.OK > 0 {
				dlgTag(fmt.Sprintf("%d 项正常", r.OK), buttonColors[btnSuccess].text, colAccentSoft)
			}
		})
		ui.Spacer()
		dlgDefaultButton("复制报告", func() {
			if text := healthReportText(*result.Peek()); text != "" {
				ui.Current().WriteClipboard(text)
				toast("已复制体检报告")
			}
		}).Disabled(func() bool {
			return loading.Get() || failure.Get() != "" || result.Get().Host.Hostname == ""
		})
		dlgDefaultButton("重新检查", load).Disabled(loading.Get)
	})
	ui.Dynamic(func() {
		if loading.Get() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10))).Children(func() {
				ui.Spinner().Style(s.Of(s.Width(24), s.Height(24), s.TextColor(drawerGreen)))
				ui.Text("正在检查主机状态…").Style(subtleSt)
			})
			return
		}
		if msg := failure.Get(); msg != "" {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24))).Children(func() {
				drawerGlyph(iconWarningSVG, 26, colWarningText)
				ui.Text(msg).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted), s.TextAlign(s.Center)))
				dlgDefaultButton("重试", load)
			})
			return
		}
		r := result.Get()
		if r.Host.Hostname == "" {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				ui.Text("暂无体检结果").Style(subtleSt)
			})
			return
		}
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
				healthHostCard(*r)
				var onZombie func()
				if len(r.Zombies) > 0 {
					onZombie = func() { zombieOpen.Set(true) }
				}
				var swapAction func() ui.Element
				if r.Swap != nil {
					sw := *r.Swap
					swapAction = func() ui.Element {
						if sw.Enabled {
							return listButton("禁用", btnDanger, func() {
								confirmDialog(ui.NewSignal(true), "关闭 Swap", "关闭所有 Swap 后，若物理内存耗尽将直接触发 OOM，确定继续？", "仍要关闭", func() { runSwap("swapoff") })
							}).Disabled(func() bool { return swapBusy.Get() })
						}
						return listButton("启用", btnSuccess, func() { runSwap("swapon") }).Disabled(func() bool { return swapBusy.Get() })
					}
				}
				healthItemsList(r.Items, onZombie, swapAction, openTool)
			})
		})
	})
	healthZombieDialog(zombieOpen, zombieBusy, result, runZombie, confirmTerminate)
}

func healthZombieDialog(open *ui.Signal[bool], busy *ui.Signal[bool], result *ui.Signal[*healthResult],
	run func(healthZombie, string), confirmTerminate func(healthZombie)) {
	dialogWithClose(open, func(panel ui.Element) {
		panel.Label("僵尸进程处理")
		panel.Style(workspacePanel(1120, 760))
		ui.Row().Style(dialogHeaderSt, s.Justify(s.Start), s.Gap(10)).Children(func() {
			dialogHeaderTitle(iconWarningSVG, btnWarning, "僵尸进程处理")
			ui.Spacer()
			ui.Dynamic(func() {
				if n := len(result.Get().Zombies); n > 0 {
					dlgTag(fmt.Sprintf("共 %d 个", n), colWarningText, colWarningSoft)
				}
			})
		})
		ui.Column().Style(dialogBodySt, s.Padding(16, 20), s.Gap(12)).Children(func() {
			zombies := result.Peek().Zombies
			if len(zombies) == 0 {
				dlgEmpty("暂无僵尸进程")
				return
			}
			manual := 0
			for _, z := range zombies {
				if z.PPID <= 1 {
					manual++
				}
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Radius(8),
				s.Background(colWarningSoft), s.BorderWidth(1), s.BorderColor(buttonColors[btnWarning].border), s.Align(s.Center))).Children(func() {
				drawerGlyph(iconWarningSVG, 16, colWarningText)
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
					ui.Text("僵尸进程无法直接结束：优先通知父进程回收，必要时再结束父进程。结束父进程可能影响其提供的服务，请谨慎确认。").Style(s.Of(s.FontSize(12), s.TextColor(buttonColors[btnWarning].text), s.BreakAll(true)))
					if manual > 0 {
						ui.Text(fmt.Sprintf("其中 %d 个父进程为系统 init，无法自动回收，请检查容器运行时或考虑重启主机。", manual)).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.BreakAll(true)))
					}
				})
				ui.Show(busy.Get, func() {
					ui.Text("处理中…").Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colWarningText), s.Shrink(0)))
				})
			})
			for _, z := range zombies {
				zombieCard(z, busy, run, confirmTerminate)
			}
		})
		formFooter(func() {
			ui.Spacer()
			dlgDefaultButton("关闭", func() { open.Set(false) })
		})
	})
}

func zombieCard(z healthZombie, busy *ui.Signal[bool],
	run func(healthZombie, string), confirmTerminate func(healthZombie)) {
	systemParent := z.PPID <= 1
	disabled := func() bool { return busy.Get() || systemParent }
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(13, 16), s.Gap(10), s.Radius(10),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center),
			s.BorderWidth(0, 0, .5, 0), s.BorderColor(colBorder), s.Padding(0, 0, 10, 0))).Children(func() {
			dlgTag("僵尸", colWarningText, colWarningSoft)
			ui.Text(z.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium),
				s.TextColor(colText), s.SingleLine(true), s.MinWidth(0), s.Grow(1))).Tooltip(z.Name)
			dlgDefaultButton("通知回收", func() { run(z, "notify") }).Disabled(disabled).
				Tooltip("向父进程发送回收信号，风险较低")
			dlgDangerButton("结束父进程", func() { confirmTerminate(z) }).Disabled(disabled).
				Tooltip("终止父进程以回收僵尸进程，可能影响其提供的服务")
		})
		detail := func(label, value string) {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Start))).Children(func() {
				ui.Text(label).Style(s.Of(s.Width(56), s.Shrink(0), s.FontSize(12), s.TextColor(colTextMuted)))
				ui.Text(value).Style(s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(colText), s.BreakAll(true))).Tooltip(value)
			})
		}
		parent := "未知进程"
		if systemParent {
			parent = "系统 init（无法处理）"
		} else if z.ParentName != "" {
			parent = z.ParentName
			if z.ParentArgs != "" {
				parent += " · " + z.ParentArgs
			}
		}
		var origin []string
		if z.ParentContainer != "" {
			origin = append(origin, "容器 "+z.ParentContainer)
		}
		if z.ParentUnit != "" {
			origin = append(origin, z.ParentUnit)
		}
		if z.ParentExe != "" {
			origin = append(origin, z.ParentExe)
		}
		detail("父进程", parent)
		if len(origin) > 0 {
			detail("来源", strings.Join(origin, " · "))
		}
		if systemParent {
			ui.Text("该僵尸进程由系统 init 托管，无法自动回收；请检查容器运行时或重启主机。").Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.BreakAll(true)))
		}
	})
}

func healthHostCard(r healthResult) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14, 16), s.Gap(12), s.Background(colSurface),
		s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(10), s.Shrink(0))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
			ui.Box().Style(s.Of(s.Width(36), s.Height(36), s.Shrink(0), s.Radius(10), s.Align(s.Center), s.Justify(s.Center), s.Background(colAccentSoft))).Children(func() {
				drawerGlyph(toolDetails["health-check"].symbol, 20, drawerGreen)
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(r.Host.Hostname).Style(s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText), s.SingleLine(true))).Tooltip(r.Host.Hostname)
				osLine := strings.TrimSpace(strings.Join([]string{r.Host.OS, r.Host.Kernel, r.Host.Architecture}, " · "))
				if osLine != "" {
					ui.Text(osLine).Style(s.Of(subtleSt, s.SingleLine(true))).Tooltip(osLine)
				}
			})
			ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Shrink(0))).Children(func() {
				if r.Danger > 0 {
					dlgTag(fmt.Sprintf("严重 %d", r.Danger), colDangerText, colDangerSoft)
				}
				if r.Warn > 0 {
					dlgTag(fmt.Sprintf("警告 %d", r.Warn), colWarningText, colWarningSoft)
				}
				if r.OK > 0 {
					dlgTag(fmt.Sprintf("正常 %d", r.OK), buttonColors[btnSuccess].text, colAccentSoft)
				}
			})
		})
		meta := func(label, value string) {
			if strings.TrimSpace(value) == "" {
				value = "—"
			}
			ui.Column().Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(label).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted)))
				ui.Text(value).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true))).Tooltip(value)
			})
		}
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(18))).Children(func() {
			meta("运行时长", r.Host.Uptime)
			cores := "—"
			if r.Host.CPUCount > 0 {
				cores = strconv.Itoa(r.Host.CPUCount)
			}
			meta("CPU 核心数", cores)
			meta("平均负载", r.Host.LoadAverage)
			meta("时区", r.Host.Timezone)
		})
	})
}

// healthActionForItem 异常项对应的处理入口：打开可执行修复动作的相关工具。
func healthActionForItem(it healthItem) (label, toolID string) {
	if it.Status != "warn" && it.Status != "danger" {
		return "", ""
	}
	switch it.Title {
	case "CPU 使用率", "系统负载":
		return "查看进程", "process-manage"
	case "内存使用率":
		return "内存排查", "memory-diagnose"
	case "磁盘空间":
		return "磁盘管理", "disk-manage"
	case "失败服务":
		return "服务管理", "service-list"
	case "时间同步":
		return "时间设置", "time-sync"
	case "防火墙状态":
		return "防火墙", "firewall"
	}
	return "", ""
}

func healthItemsList(items []healthItem, onZombie func(), swapAction func() ui.Element, openTool func(string)) {
	for i := 0; i < len(items); {
		group := items[i].Group
		j := i
		for j < len(items) && items[j].Group == group {
			j++
		}
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
			if group != "" {
				ui.Text(group).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colTextMuted), s.Padding(2, 2, 0, 2)))
			}
			for _, item := range items[i:j] {
				item := item
				var onClick func()
				if item.Title == "僵尸进程" {
					onClick = onZombie
				}
				var action func() ui.Element
				switch {
				case item.Title == "Swap 使用":
					action = swapAction
				case item.Title == "僵尸进程" && item.Status == "warn" && onZombie != nil:
					action = func() ui.Element {
						return listButton("处理", btnWarning, onZombie).Tooltip("查看并处理僵尸进程")
					}
				default:
					if label, toolID := healthActionForItem(item); toolID != "" {
						action = func() ui.Element {
							return listButton(label, btnDefault, func() { openTool(toolID) })
						}
					}
				}
				healthItemRow(item, onClick, action)
			}
		})
		i = j
	}
}

func healthStatusStyle(status string) (fg, bg s.Color, label string) {
	switch status {
	case "ok":
		return buttonColors[btnSuccess].text, colAccentSoft, "正常"
	case "warn":
		return colWarningText, colWarningSoft, "警告"
	case "danger":
		return colDangerText, colDangerSoft, "严重"
	default:
		return colTextMuted, colMuted, "信息"
	}
}

func healthItemRow(it healthItem, onClick func(), action func() ui.Element) {
	fg, bg, label := healthStatusStyle(it.Status)
	rowStyle := s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(5), s.Radius(9),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))
	if onClick != nil {
		rowStyle = s.Of(rowStyle, s.Cursor(s.CursorPointer), s.Hover(s.Background(colSidebar)))
	}
	row := ui.Column().Style(rowStyle)
	if onClick != nil {
		row = row.OnClick(onClick).Tooltip("点击查看并处理僵尸进程")
	}
	row.Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Box().Style(s.Of(s.Width(8), s.Height(8), s.Shrink(0), s.Radius(4), s.Background(fg)))
			ui.Text(it.Title).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText), s.SingleLine(true), s.Shrink(0)))
			ui.Spacer()
			if it.Value != "" {
				ui.Text(it.Value).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(fg), s.SingleLine(true), s.MinWidth(0))).Tooltip(it.Value)
			}
			dlgTag(label, fg, bg)
			if action != nil {
				action()
			}
			if onClick != nil {
				drawerGlyph(iconChevronRightSVG, 14, colTextMuted)
			}
		})
		if it.Detail != "" {
			ui.Text(it.Detail).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.BreakAll(true)))
		}
		if it.Advice != "" {
			ui.Text("建议：" + it.Advice).Style(s.Of(s.FontSize(12), s.TextColor(buttonColors[btnWarning].text), s.BreakAll(true)))
		}
	})
}

func healthReportText(r healthResult) string {
	if r.Host.Hostname == "" {
		return ""
	}
	var b strings.Builder
	b.WriteString("主机体检报告\n")
	fmt.Fprintf(&b, "主机：%s\n", r.Host.Hostname)
	if r.Host.OS != "" {
		fmt.Fprintf(&b, "系统：%s\n", strings.TrimSpace(strings.Join([]string{r.Host.OS, r.Host.Kernel}, " ")))
	}
	fmt.Fprintf(&b, "检查时间：%s\n", r.CheckedAt)
	fmt.Fprintf(&b, "结果：严重 %d / 警告 %d / 正常 %d\n", r.Danger, r.Warn, r.OK)
	last := ""
	for _, it := range r.Items {
		if it.Group != last {
			fmt.Fprintf(&b, "\n[%s]\n", it.Group)
			last = it.Group
		}
		_, _, label := healthStatusStyle(it.Status)
		fmt.Fprintf(&b, "- [%s] %s：%s\n", label, it.Title, it.Value)
		if it.Detail != "" {
			fmt.Fprintf(&b, "  %s\n", it.Detail)
		}
		if it.Advice != "" {
			fmt.Fprintf(&b, "  建议：%s\n", it.Advice)
		}
	}
	return strings.TrimRight(b.String(), "\n")
}
