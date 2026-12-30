package appui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

// memoryFormatMB 参考 MemoryDiagnoseDialog 的 formatMB：>=1024MB 显示 GB，其余按大小保留 0/1 位小数。
func memoryFormatMB(v float64) string {
	if v < 0 {
		v = 0
	}
	if v >= 1024 {
		return fmt.Sprintf("%.2f GB", v/1024)
	}
	if v >= 100 {
		return fmt.Sprintf("%.0f MB", v)
	}
	return fmt.Sprintf("%.1f MB", v)
}

// memoryFormatPct 参考 formatPct：保留 1 位小数。
func memoryFormatPct(v float64) string { return fmt.Sprintf("%.1f%%", v) }

// memoryClampPct 参考 clampPct：限制到 0~100，用于进度条宽度。
func memoryClampPct(v float64) float64 { return max(0, min(100, v)) }

// memoryProgressColor 参考 progressColor：>=90 红、>=75 橙、其余绿。
func memoryProgressColor(v float64) s.Color {
	switch {
	case v >= 90:
		return colDangerText
	case v >= 75:
		return colWarningText
	}
	return colAccent
}

// memoryTabs 分段标签，OOM 事件标签内带事件数量徽标（参考 el-tag effect="dark"）。
func memoryTabs(sel *ui.Signal[int], oomCount func() int) {
	labels := []string{"OOM 事件", "Swap 明细", "内存占用 Top 10", "原始数据"}
	ui.Row().Style(s.Of(s.Gap(2), s.Padding(3), s.Radius(10), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Background(colMuted))).Children(func() {
		for i, label := range labels {
			i, label := i, label
			active := func() bool { return sel.Get() == i }
			ui.Row().Style(s.Of(s.Height(28), s.Padding(0, 14), s.MinWidth(88), s.Radius(7), s.Align(s.Center),
				s.Justify(s.Center), s.Gap(6), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
					if active() {
						return s.Of(s.Background(colAccent), s.TextColor(colAccentWhite))
					}
					return s.Of(s.Background(s.Transparent), s.TextColor(colTextMuted))
				}))).OnClick(func() { sel.Set(i) }).Children(func() {
				ui.Text(label).Style(s.Of(s.FontSize(13), s.NoWrap(true), s.Dynamic(func() s.Attr {
					if active() {
						return s.Of(s.FontWeight(s.Medium), s.TextColor(colAccentWhite))
					}
					return s.TextColor(colTextMuted)
				})))
				if i == 0 {
					ui.Show(func() bool { return oomCount() > 0 }, func() {
						ui.Box().Style(s.Of(s.MinWidth(18), s.Height(16), s.Padding(0, 5), s.Radius(999),
							s.Align(s.Center), s.Justify(s.Center), s.Background(colDangerText))).Children(func() {
							ui.Text(strconv.Itoa(oomCount())).Style(s.Of(s.FontSize(10), s.FontWeight(s.Semibold),
								s.TextColor(colAccentWhite), s.NoWrap(true)))
						})
					})
				}
			})
		}
	})
}

// memoryOverviewCard 概览卡片：标题、主数值、可选进度条与脚注。
func memoryOverviewCard(label, value string, pct float64, showBar bool, foots ...string) ui.Element {
	return ui.Column().Style(s.Of(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Gap(6), s.Padding(12, 16),
		s.Radius(10), s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSurface))).Children(func() {
		ui.Text(label).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted), s.SingleLine(true)))
		ui.Text(value).Style(s.Of(s.FontSize(22), s.FontWeight(s.Semibold), s.TextColor(colText), s.SingleLine(true)))
		if showBar {
			usageTrack(pct, memoryProgressColor(pct))
		}
		for _, foot := range foots {
			if foot == "" {
				continue
			}
			ui.Text(foot).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true), s.Width(s.Fill))).
				Tooltip(foot)
		}
	})
}

// memoryDiagnoseSource 内存诊断数据源；测试可注入假数据。
type memoryDiagnoseSource func() (terminal.MemoryDiagnoseResult, error)

// memoryDiagnoseDialog 复刻 MemoryDiagnoseDialog.vue：概览卡片 + OOM/Swap/Top10/原始
// 四段结果 + 刷新、清理缓存、Swap 操作（含 sudo 密码重试）。
func memoryDiagnoseDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	memoryDiagnoseView(app, t, panel, sessionID, func() (terminal.MemoryDiagnoseResult, error) {
		var resp struct {
			terminal.MemoryDiagnoseResult
			Success bool `json:"success"`
		}
		err := app.Client.Post("/api/ssh/memory/diagnose", map[string]any{"session_id": sessionID}, &resp)
		return resp.MemoryDiagnoseResult, err
	})
}

// memoryDiagnoseDialogWith 便于测试注入数据源的入口。
func memoryDiagnoseDialogWith(app *App, t *TerminalTab, panel ui.Element, source memoryDiagnoseSource) {
	memoryDiagnoseView(app, t, panel, t.SessionID, source)
}

func memoryDiagnoseView(app *App, t *TerminalTab, panel ui.Element, sessionID string, diagnose memoryDiagnoseSource) {
	tab := ui.NewSignal(0)
	overview := ui.NewSignal(terminal.MemoryOverview{})
	swappiness := ui.NewSignal(-1)
	oom := ui.NewSignalFunc([]terminal.OOMEvent{}, nil)
	swaps := ui.NewSignalFunc([]terminal.SwapEntry{}, nil)
	top := ui.NewSignalFunc([]terminal.ProcessStats{}, nil)
	rawFree := ui.NewSignal("")
	rawSwap := ui.NewSignal("")
	rawOOM := ui.NewSignal("")
	loading := ui.NewSignal(false)
	submitting := ui.NewSignal(false)
	failure := ui.NewSignal("")
	updated := ui.NewSignal("")
	topSort := ui.NewSignal(ui.SortOrder{Column: "内存", Descending: true})
	topShown := ui.NewMemoFunc(func() []terminal.ProcessStats {
		list := slices.Clone(top.Get())
		desc := topSort.Get().Descending
		if topSort.Get().Column == "内存" {
			slices.SortStableFunc(list, func(a, b terminal.ProcessStats) int {
				d := 0
				switch {
				case a.MemoryMB < b.MemoryMB:
					d = -1
				case a.MemoryMB > b.MemoryMB:
					d = 1
				}
				if desc {
					d = -d
				}
				return d
			})
		} else {
			slices.SortStableFunc(list, func(a, b terminal.ProcessStats) int {
				d := strings.Compare(a.Name, b.Name)
				if desc {
					d = -d
				}
				return d
			})
		}
		return list
	}, nil)

	closed := false
	ui.OnCleanup(func() { closed = true })

	load := func() {
		if closed {
			return
		}
		loading.Set(true)
		failure.Set("")
		go func() {
			resp, err := diagnose()
			app.schedule(func() {
				if closed {
					return
				}
				loading.Set(false)
				if t.SessionID != sessionID {
					failure.Set("连接已变更，请重新打开内存排查")
					return
				}
				if err != nil {
					failure.Set(err.Error())
					return
				}
				overview.Set(resp.Overview)
				swappiness.Set(resp.Swappiness)
				oom.Set(resp.OOMEvents)
				swaps.Set(resp.Swaps)
				top.Set(resp.TopMemory)
				rawFree.Set(resp.RawFree)
				rawSwap.Set(resp.RawSwapon)
				rawOOM.Set(resp.RawOOM)
				updated.Set("更新于 " + time.Now().Format("15:04:05"))
			})
		}()
	}

	// memoryAct 通用动作：POST → 成功后刷新；需要 sudo 时沿用统一密码弹窗重试。
	memoryAct := func(path string, body map[string]any, okMsg string) {
		if submitting.Peek() {
			return
		}
		submitting.Set(true)
		req := map[string]any{"session_id": sessionID}
		for k, v := range body {
			req[k] = v
		}
		var retry func()
		retry = func() {
			app.schedule(func() { submitting.Set(true) })
			go func() {
				var resp map[string]any
				err := app.Client.Post(path, req, &resp)
				app.schedule(func() {
					if closed {
						return
					}
					submitting.Set(false)
					if err != nil {
						sudoRetry(app, sessionID, err, retry)
						return
					}
					msg := MapString(resp, "message")
					if msg == "" {
						msg = okMsg
					}
					toast(msg)
					load()
				})
			}()
		}
		retry()
	}

	dropCaches := func(level int) {
		labels := map[int]string{1: "页缓存", 2: "目录项和 inode 缓存", 3: "全部缓存"}
		confirmDialog(ui.NewSignal(true), "清理内存缓存",
			"确定清理"+labels[level]+"？生产环境执行可能引起短暂的 IO 升高。", "清理", func() {
				memoryAct("/api/ssh/memory/drop-caches", map[string]any{"level": level}, "缓存已清理")
			})
	}
	swapAction := func(command string) {
		switch command {
		case "swappiness":
			open := ui.NewSignal(true)
			value := ui.NewSignal(func() string {
				if cur := swappiness.Peek(); cur >= 0 {
					return strconv.Itoa(cur)
				}
				return "60"
			}())
			modalDialog(open, "设置 vm.swappiness", 440, func() {
				ui.Text("设置 vm.swappiness（0~200）：0 表示尽量不用 Swap，100 表示积极使用。").Style(subtleSt)
				ui.TextInput(value).Placeholder("0–200").Style(inputSt)
			}, func() {
				dlgDefaultButton("取消", func() { open.Set(false) })
				dlgPrimaryButton("确定", func() {
					n, err := strconv.Atoi(strings.TrimSpace(value.Peek()))
					if err != nil || n < 0 || n > 200 {
						toast("请输入 0~200 的整数")
						return
					}
					open.Set(false)
					memoryAct("/api/ssh/memory/swap", map[string]any{"action": "swappiness", "swappiness": n}, "swappiness 已更新")
				})
			})
		case "swapoff":
			confirmDialog(ui.NewSignal(true), "关闭 Swap",
				"关闭所有 Swap 后，若物理内存耗尽将直接触发 OOM，确定继续？", "仍要关闭", func() {
					memoryAct("/api/ssh/memory/swap", map[string]any{"action": "swapoff"}, "Swap 设置已生效")
				})
		default:
			memoryAct("/api/ssh/memory/swap", map[string]any{"action": command}, "Swap 设置已生效")
		}
	}

	panel.Style(toolDialogPanelStyle())
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Shrink(0), s.Padding(16, 48, 16, 20), s.Align(s.Center),
		s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 0, 0, 28))).Children(func() {
			ui.Column().Style(s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Justify(s.Center))).Children(func() {
				ui.Text("内存 / Swap / OOM 排查").Style(s.Of(titleSt, s.NoWrap(true)))
			})
			memoryTabs(tab, func() int { return len(oom.Get()) })
		})
	})

	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16, 20), s.Gap(12))).Children(func() {
		openLoad(load)

		// 工具栏：左「刷新」，右「清理缓存」「Swap 操作」
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Align(s.Center), s.Radius(8),
			s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Show(loading.Get, func() { ui.Spinner() })
			dlgDefaultButton("刷新", load).Disabled(func() bool { return loading.Get() })
			ui.Spacer()
			ui.Dynamic(func() {
				if u := updated.Get(); u != "" {
					ui.Text(u).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.NoWrap(true)))
				}
			})
			ui.Show(submitting.Get, func() { ui.Spinner() })
			actionMenu("清理缓存", btnRegular, func(m *ui.Menu) {
				for i, label := range []string{"仅清理页缓存 (1)", "清理目录项和 inode (2)", "清理全部缓存 (3)"} {
					level := i + 1
					m.Item(label).OnClick(func() { dropCaches(level) })
				}
			}).Disabled(func() bool { return submitting.Get() || loading.Get() })
			actionMenu("Swap 操作", btnRegular, func(m *ui.Menu) {
				m.Item("开启全部 Swap (swapon -a)").OnClick(func() { swapAction("swapon") })
				m.Item("关闭全部 Swap (swapoff -a)").Danger().OnClick(func() { swapAction("swapoff") })
				m.Separator()
				m.Item("设置 vm.swappiness").OnClick(func() { swapAction("swappiness") })
			}).Disabled(func() bool { return submitting.Get() || loading.Get() })
		})

		// 刷新失败提示条
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Radius(8), s.Align(s.Center),
				s.Background(colDangerSoft), s.BorderWidth(1), s.BorderColor(colDangerText), s.Shrink(0))).Children(func() {
				icon("warning", 15, colDangerText)
				ui.Text("读取内存诊断失败：" + failure.Get()).Style(s.Of(s.FontSize(12), s.TextColor(colDangerText), s.Grow(1), s.SingleLine(true))).Tooltip(failure.Get())
				actionButton("重试", btnDanger, btnToolbar, load)
			})
		})

		// 加载骨架
		ui.Show(func() bool { return loading.Get() && failure.Get() == "" && updated.Get() == "" }, func() {
			memorySkeleton()
		})

		// 内容区（概览 + 分页）
		ui.Show(func() bool { return !(loading.Get() && failure.Get() == "" && updated.Get() == "") }, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(14))).Children(func() {
				// 概览卡片
				ui.Dynamic(func() {
					ov := overview.Get()
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Stretch), s.Shrink(0))).Children(func() {
						memoryOverviewCard("内存使用率", memoryFormatPct(ov.UsagePercent), memoryClampPct(ov.UsagePercent), true,
							memoryFormatMB(ov.UsedMB)+" / "+memoryFormatMB(ov.TotalMB))
						memoryOverviewCard("可用内存", memoryFormatMB(ov.AvailableMB), 0, false,
							"空闲 "+memoryFormatMB(ov.FreeMB),
							"Buff/Cache "+memoryFormatMB(ov.BuffCacheMB))
						memoryOverviewCard("Swap 使用率", memoryFormatPct(ov.SwapPercent), memoryClampPct(ov.SwapPercent), true,
							memoryFormatMB(ov.SwapUsedMB)+" / "+memoryFormatMB(ov.SwapTotalMB))
						sw := "—"
						if v := swappiness.Get(); v >= 0 {
							sw = strconv.Itoa(v)
						}
						memoryOverviewCard("swappiness", sw, 0, false,
							"0=尽量不用 Swap，100=积极使用",
							fmt.Sprintf("OOM 记录：%d 条", len(oom.Get())))
					})
				})

				// 分页内容
				ui.DynamicOn(tab.Get, func(idx int) {
					switch idx {
					case 0:
						oomPane(oom.Peek(), rawOOM.Peek())
					case 1:
						swapPane(swaps.Peek())
					case 2:
						topPane(topShown, topSort)
					case 3:
						rawPane(rawFree.Peek(), rawSwap.Peek(), rawOOM.Peek())
					}
				})
			})
		})
	})

	// 底部分隔栏：数据来源说明 + 关闭
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Shrink(0), s.Padding(12, 20), s.Gap(10), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
		ui.Text("数据来源：free -m · swapon -s · dmesg / journalctl").Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true), s.MinWidth(0))).Tooltip("数据来源：free -m · swapon -s · dmesg / journalctl")
		ui.Spacer()
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// memorySkeleton 首次加载骨架屏。
func memorySkeleton() {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(4), s.Gap(14))).Children(func() {
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Spinner()
			ui.Text("正在读取内存 / Swap / OOM 信息…").Style(subtleSt)
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
			for i := 0; i < 4; i++ {
				ui.Column().Style(s.Of(s.Basis(0), s.Grow(1), s.MinWidth(0), s.Gap(8), s.Padding(12, 16), s.Radius(10),
					s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSurface))).Children(func() {
					servicePlaceholder(72, 12, false)
					servicePlaceholder(96, 20, false)
					servicePlaceholder(0, 6, true)
					servicePlaceholder(float32(110+i*12), 10, false)
				})
			}
		})
		dlgTableWrap(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Padding(14), s.Gap(12))).Children(func() {
				for i := 0; i < 6; i++ {
					ui.Row().Style(s.Of(s.Gap(14), s.Align(s.Center))).Children(func() {
						servicePlaceholder(120, 12, false)
						servicePlaceholder(0, 12, true)
						servicePlaceholder(60, 12, false)
					})
				}
			})
		})
	})
}

// oomPane OOM 事件分页。
func oomPane(events []terminal.OOMEvent, rawOOM string) {
	dlgTableWrap(func() {
		if len(events) == 0 {
			msg := "未解析到 OOM 记录"
			if rawOOM == "" {
				msg = "未发现 OOM 记录（读取 dmesg/journalctl 可能需要 root 权限）"
			}
			logNotice("check", msg, "", nil)
			return
		}
		ui.Table(events, func(v terminal.OOMEvent) string { return v.Time + "\x00" + v.Process + "\x00" + strconv.Itoa(v.PID) }, []ui.TableColumn{
			{Title: "时间", Width: 210},
			{Title: "进程", Width: 130},
			{Title: "PID", Width: 80},
			{Title: "原始日志", Width: 0},
		}, func(v terminal.OOMEvent, col int) {
			switch col {
			case 0:
				ui.Text(v.Time).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true))).Tooltip(v.Time)
			case 1:
				ui.Text(v.Process).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colDangerText), s.SingleLine(true))).Tooltip(v.Process)
			case 2:
				ui.Text(strconv.Itoa(v.PID)).Style(s.Of(monoSt, s.FontSize(12), s.TextColor(colTextMuted)))
			case 3:
				ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.MinWidth(0))).Children(func() {
					ui.Text(v.Detail).Style(s.Of(monoSt, s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true), s.Grow(1), s.MinWidth(0))).Tooltip(v.Detail)
					copyChip(nil, v.Detail)
				})
			}
		}).RowHeight(44).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0))).Label("OOM 事件")
	})
}

// swapPane Swap 明细分页。
func swapPane(swaps []terminal.SwapEntry) {
	dlgTableWrap(func() {
		if len(swaps) == 0 {
			logNotice("check", "当前未启用 Swap 分区或文件", "", nil)
			return
		}
		ui.Table(swaps, func(v terminal.SwapEntry) string { return v.Filename + "\x00" + strconv.Itoa(v.Priority) }, []ui.TableColumn{
			{Title: "设备 / 文件", Width: 0},
			{Title: "类型", Width: 110},
			{Title: "总大小", Width: 110, Align: s.End},
			{Title: "已使用", Width: 110, Align: s.End},
			{Title: "优先级", Width: 90, Align: s.Center},
		}, func(v terminal.SwapEntry, col int) {
			switch col {
			case 0:
				ui.Text(v.Filename).Style(s.Of(monoSt, s.FontSize(12), s.TextColor(colText), s.SingleLine(true))).Tooltip(v.Filename)
			case 1:
				dlgTag(v.Type, colInfoText, colInfoSoft)
			case 2:
				ui.Text(memoryFormatMB(v.SizeMB)).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
			case 3:
				pct := 0.0
				if v.SizeMB > 0 {
					pct = v.UsedMB / v.SizeMB * 100
				}
				ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Justify(s.End))).Children(func() {
					ui.Box().Style(s.Of(s.Width(56), s.Height(4), s.Radius(2), s.Background(colMuted), s.Shrink(0))).Children(func() {
						if pct > 0 {
							ui.Box().Style(s.Of(s.Width(s.Percent(float32(memoryClampPct(pct)))), s.Height(4), s.Radius(2), s.Background(memoryProgressColor(pct))))
						}
					})
					ui.Text(memoryFormatMB(v.UsedMB)).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.NoWrap(true)))
				})
			case 4:
				ui.Text(strconv.Itoa(v.Priority)).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
			}
		}).RowHeight(44).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0))).Label("Swap 明细")
	})
}

// topPane 内存占用 Top 10 分页（可按占用排序）。
func topPane(shown *ui.Memo[[]terminal.ProcessStats], sortSig *ui.Signal[ui.SortOrder]) {
	dlgTableWrap(func() {
		ui.Dynamic(func() {
			list := shown.Get()
			if len(list) == 0 {
				logNotice("check", "暂无进程数据", "", nil)
				return
			}
			maxMem := 1.0
			for _, v := range list {
				if v.MemoryMB > maxMem {
					maxMem = v.MemoryMB
				}
			}
			ui.Table(list, func(v terminal.ProcessStats) string { return v.Name + "\x00" + v.ExePath + "\x00" + v.Command }, []ui.TableColumn{
				{Title: "进程", Width: 0, Sortable: true},
				{Title: "路径", Width: 0},
				{Title: "内存", Width: 170, Align: s.End, Sortable: true},
				{Title: "占比", Width: 90, Align: s.End},
			}, func(v terminal.ProcessStats, col int) {
				switch col {
				case 0:
					ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.MinWidth(0))).Children(func() {
						ui.Text(v.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText), s.SingleLine(true), s.MinWidth(0))).Tooltip(v.Name)
						if v.Command != "" {
							copyChip(nil, v.Command)
						}
					})
				case 1:
					p := strings.TrimSpace(v.ExePath)
					if p == "" {
						p = strings.TrimSpace(v.Command)
					}
					if p == "" {
						p = "—"
					}
					ui.Text(p).Style(s.Of(monoSt, s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true))).Tooltip(p)
				case 2:
					ratio := float32(v.MemoryMB * 100 / maxMem)
					if ratio < 4 {
						ratio = 4
					}
					ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Justify(s.End))).Children(func() {
						ui.Box().Style(s.Of(s.Width(56), s.Height(4), s.Radius(2), s.Background(colMuted), s.Shrink(0))).Children(func() {
							ui.Box().Style(s.Of(s.Width(s.Percent(ratio)), s.Height(4), s.Radius(2), s.Background(colInfoText)))
						})
						ui.Text(memoryFormatMB(v.MemoryMB)).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText), s.NoWrap(true)))
					})
				case 3:
					ui.Text(memoryFormatPct(v.MemoryPercent)).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted), s.NoWrap(true)))
				}
			}).Sort(sortSig).RowHeight(46).Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.MinHeight(0))).Label("内存占用 Top 10")
		})
	})
}

// rawPane 原始数据分页：free -m / swapon -s / OOM 原日志。
func rawPane(rawFree, rawSwap, rawOOM string) {
	blocks := []struct{ title, text, empty string }{
		{"free -m", rawFree, "—"},
		{"swapon -s", rawSwap, "—"},
		{"dmesg / journalctl OOM", rawOOM, "无权限或无记录"},
	}
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Radius(8),
		s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSurface))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(12))).Children(func() {
			for _, b := range blocks {
				text := b.text
				if strings.TrimSpace(text) == "" {
					text = b.empty
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Radius(8), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Align(s.Center), s.Background(colSidebar),
						s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
						ui.Text(b.title).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colTextMuted)))
						ui.Spacer()
						copyChip(nil, text)
					})
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Padding(12), s.Background(colSurface))).Children(func() {
						ui.Text(text).Style(s.Of(monoSt, s.FontSize(12), s.TextColor(colText), s.LineHeight(1.55)))
					})
				})
			}
		})
	})
}
