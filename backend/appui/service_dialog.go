package appui

import (
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// serviceItem 服务条目（与后端 HostService 对应）。
type serviceItem struct {
	Name        string `json:"name"`
	Address     string `json:"address"`
	State       string `json:"state"`
	SubState    string `json:"sub_state"`
	Description string `json:"description"`
	Manager     string `json:"manager"`
}

func serviceStateKey(v serviceItem) string {
	st := strings.ToLower(strings.TrimSpace(v.State))
	switch st {
	case "active", "activating", "reloading":
		if st == "active" {
			return "running"
		}
		return st
	case "inactive", "deactivating", "dead":
		if st == "dead" {
			return "stopped"
		}
		return st
	}
	if st == "" {
		return "unknown"
	}
	return st
}

func serviceIsRunning(v serviceItem) bool { return serviceStateKey(v) == "running" }
func serviceIsFailed(v serviceItem) bool  { return serviceStateKey(v) == "failed" }

func serviceStateLabel(v serviceItem) string {
	switch serviceStateKey(v) {
	case "running":
		return "运行中"
	case "stopped":
		return "已停止"
	case "failed":
		return "失败"
	case "activating":
		return "启动中"
	case "deactivating":
		return "停止中"
	case "reloading":
		return "重载中"
	}
	if s := strings.TrimSpace(v.State); s != "" {
		return s
	}
	return "未知"
}

func serviceStateStyle(v serviceItem) (fg, bg, dot s.Color) {
	switch serviceStateKey(v) {
	case "running":
		return colAccentHover, colAccentSoft, colAccent
	case "failed":
		return colDangerText, colDangerSoft, colDangerText
	case "stopped":
		return colTextMuted, colMuted, colTextMuted
	default:
		return colWarningText, colWarningSoft, colWarningText
	}
}

func serviceFilterByState(v serviceItem, filter string) bool {
	switch filter {
	case "running":
		return serviceIsRunning(v)
	case "stopped":
		return serviceStateKey(v) == "stopped"
	case "failed":
		return serviceIsFailed(v)
	}
	return true
}

func serviceMatches(v serviceItem, query string) bool {
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return true
	}
	hay := strings.ToLower(v.Name + " " + v.Address + " " + v.State + " " + v.SubState + " " + v.Description + " " + v.Manager)
	return strings.Contains(hay, q)
}

// filterServices 按状态和关键字过滤。
func filterServices(list []serviceItem, stateFilter, query string) []serviceItem {
	out := make([]serviceItem, 0, len(list))
	for _, it := range list {
		if !serviceFilterByState(it, stateFilter) || !serviceMatches(it, query) {
			continue
		}
		out = append(out, it)
	}
	return out
}

// sortServices 按表格排序信号排序；默认按服务名升序。
func sortServices(list []serviceItem, order ui.SortOrder) []serviceItem {
	out := slices.Clone(list)
	desc := order.Descending
	cmp := func(a, b serviceItem) int {
		d := 0
		switch order.Column {
		case "服务地址":
			d = strings.Compare(strings.ToLower(a.Address), strings.ToLower(b.Address))
		case "状态":
			rank := func(v serviceItem) int {
				switch serviceStateKey(v) {
				case "running":
					return 0
				case "failed":
					return 1
				case "stopped":
					return 3
				}
				return 2
			}
			d = rank(a) - rank(b)
		default:
			d = strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name))
		}
		if desc {
			d = -d
		}
		return d
	}
	slices.SortStableFunc(out, func(a, b serviceItem) int {
		if d := cmp(a, b); d != 0 {
			return d
		}
		return strings.Compare(a.Name, b.Name)
	})
	return out
}

type serviceSummary struct {
	total, running, stopped, failed, other int
}

func summarizeServices(list []serviceItem) serviceSummary {
	var sum serviceSummary
	for _, it := range list {
		sum.total++
		switch serviceStateKey(it) {
		case "running":
			sum.running++
		case "stopped":
			sum.stopped++
		case "failed":
			sum.failed++
		default:
			sum.other++
		}
	}
	return sum
}

func serviceActionLabel(action string) string {
	switch action {
	case "start":
		return "启动"
	case "stop":
		return "停止"
	case "restart":
		return "重启"
	}
	return action
}

func serviceActionConfirm(v serviceItem, action string) (title, msg string) {
	label := serviceActionLabel(action)
	title = "确认" + label
	switch action {
	case "start":
		msg = "确定启动服务「" + v.Name + "」？"
	case "stop":
		msg = "确定停止服务「" + v.Name + "」？停止后相关业务可能中断。"
	case "restart":
		msg = "确定重启服务「" + v.Name + "」？重启期间服务会短暂中断。"
	}
	return title, msg
}

func copyableServiceValue(v string) bool {
	v = strings.TrimSpace(v)
	return v != "" && v != "-"
}

// servicePlaceholder 骨架屏占位条。
func servicePlaceholder(width float32, height float32, grow bool) ui.Element {
	st := s.Of(s.Width(width), s.Height(height), s.Radius(height/2), s.Background(colMuted), s.Shrink(0))
	if grow {
		st = s.Of(s.Grow(1), s.MinWidth(0), s.Height(height), s.Radius(height/2), s.Background(colMuted))
	}
	return ui.Box().Style(st)
}

// serviceSkeleton 加载骨架屏。
func serviceSkeleton() ui.Element {
	return ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Padding(12, 14), s.Gap(14))).Children(func() {
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Spinner()
			ui.Text("正在读取 systemd 服务列表…").Style(subtleSt)
		})
		for i := 0; i < 6; i++ {
			ui.Row().Style(s.Of(s.Gap(14), s.Align(s.Center))).Children(func() {
				servicePlaceholder(float32(150+i%3*30), 14, false)
				servicePlaceholder(0, 14, true)
				servicePlaceholder(float32(64+i%2*16), 22, false)
				servicePlaceholder(120, 22, false)
			})
		}
	})
}

// serviceStatePill 状态胶囊（圆点 + 标签 + 子状态提示）。
func serviceStatePill(v serviceItem) ui.Element {
	fg, bg, dot := serviceStateStyle(v)
	tip := "状态：" + strings.TrimSpace(v.State)
	if v.SubState != "" {
		tip += " · 子状态：" + v.SubState
	}
	if v.Manager != "" {
		tip += " · 管理器：" + v.Manager
	}
	return ui.Row().Style(s.Of(s.Gap(6), s.Padding(3, 9), s.Radius(999), s.Background(bg), s.Align(s.Center),
		s.Shrink(0))).Tooltip(tip).Children(func() {
		ui.Box().Style(s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(dot)))
		ui.Text(serviceStateLabel(v)).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(fg), s.NoWrap(true)))
	})
}

// serviceActionButton 行内操作按钮：支持忙碌标签与全局禁用。
func serviceActionButton(label, busyLabel string, busy *ui.Signal[string], key string,
	fg, bg, border s.Color, onClick func()) ui.Element {
	return ui.Button(func() string {
		if busy.Get() == key {
			return busyLabel
		}
		return label
	}).Style(s.Of(s.Height(26), s.Padding(0, 10), s.FontSize(12), s.Radius(6), s.Background(bg),
		s.TextColor(fg), s.BorderWidth(1), s.BorderColor(border), s.Cursor(s.CursorPointer))).
		Disabled(func() bool { return busy.Get() != "" }).OnClick(onClick)
}

// serviceStateFilterChip 状态筛选胶囊（带数量）。
func serviceStateFilterChip(label string, sel *ui.Signal[string], value string, count func() int, fg, bg, border s.Color) ui.Element {
	active := func() bool { return sel.Get() == value }
	return ui.Row().Style(s.Of(s.Height(30), s.Padding(0, 10), s.Gap(6), s.Radius(999), s.BorderWidth(1),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Shrink(0),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.Background(bg), s.BorderColor(border))
			}
			return s.Of(s.Background(colSurface), s.BorderColor(colBorder))
		}))).OnClick(func() { sel.Set(value) }).Children(func() {
		ui.Text(label).Style(s.Of(s.FontSize(12), s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.FontWeight(s.Medium), s.TextColor(fg))
			}
			return s.TextColor(colTextMuted)
		})))
		ui.Text(func() string { return strconv.Itoa(count()) }).Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium),
			s.TextColor(func() s.Color {
				if active() {
					return fg
				}
				return colTextMuted
			}())))
	})
}

// serviceManageDialog 服务管理窗口（商业级）：状态汇总筛选、可排序列、行内操作忙碌态、
// 操作确认、详情窗口、骨架屏、错误重试与空状态。
func serviceManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]serviceItem{}, nil)
	loading := ui.NewSignal(true)
	errMsg := ui.NewSignal("")
	keyword := ui.NewSignal("")
	stateFilter := ui.NewSignal("all")
	busy := ui.NewSignal("")
	updated := ui.NewSignal("")
	selected := ui.NewSignal("")
	detail := ui.NewSignal[*serviceItem](nil)
	sortSig := ui.NewSignal(ui.SortOrder{})
	gen := 0

	shown := ui.NewMemoFunc(func() []serviceItem {
		list := items.Get()
		f := stateFilter.Get()
		q := keyword.Get()
		order := sortSig.Get()
		return sortServices(filterServices(list, f, q), order)
	}, slices.Equal)

	load := func() {
		if sessionID == "" {
			app.schedule(func() {
				loading.Set(false)
				errMsg.Set("终端会话未连接")
			})
			return
		}
		gen++
		my := gen
		app.schedule(func() {
			loading.Set(true)
			errMsg.Set("")
		})
		go func() {
			var resp struct {
				Success bool          `json:"success"`
				Data    []serviceItem `json:"data"`
				Error   string        `json:"error"`
			}
			err := app.Client.Get(withQuery("/api/ssh/service-list", map[string]string{
				"session_id": sessionID, "_t": strconv.FormatInt(time.Now().UnixMilli(), 10),
			}), &resp)
			app.schedule(func() {
				if my != gen || t.SessionID != sessionID {
					return
				}
				loading.Set(false)
				if err != nil {
					errMsg.Set(err.Error())
					return
				}
				if !resp.Success {
					msg := resp.Error
					if msg == "" {
						msg = "获取服务列表失败"
					}
					errMsg.Set(msg)
					return
				}
				if resp.Data == nil {
					resp.Data = []serviceItem{}
				}
				items.Set(resp.Data)
				updated.Set("更新于 " + time.Now().Format("15:04:05"))
			})
		}()
	}

	runAction := func(v serviceItem, action string) {
		key := v.Name + "|" + action
		label := serviceActionLabel(action)
		app.schedule(func() { busy.Set(key) })
		go func() {
			var resp struct {
				Success bool   `json:"success"`
				Message string `json:"message"`
				Error   string `json:"error"`
			}
			err := app.Client.Post("/api/ssh/service/action", map[string]any{
				"session_id": sessionID, "name": v.Name, "action": action,
			}, &resp)
			app.schedule(func() {
				if busy.Peek() == key {
					busy.Set("")
				}
				if err != nil {
					toastError(err)
					return
				}
				msg := resp.Message
				if msg == "" {
					msg = label + "成功"
				}
				toast(msg)
				load()
			})
		}()
	}

	confirmAction := func(v serviceItem, action string) {
		title, msg := serviceActionConfirm(v, action)
		ok := serviceActionLabel(action)
		confirmDialog(ui.NewSignal(true), title, msg, "确认"+ok, func() { runAction(v, action) })
	}

	// 操作按钮组（行内与详情共用）
	actionButtons := func(v serviceItem) {
		ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
			running := serviceIsRunning(v)
			failed := serviceIsFailed(v)
			if !running {
				key := v.Name + "|start"
				serviceActionButton("启动", "启动中…", busy, key,
					colAccentHover, colAccentSoft, colAccent,
					func() { confirmAction(v, "start") })
			}
			if running {
				key := v.Name + "|stop"
				serviceActionButton("停止", "停止中…", busy, key,
					colDangerText, colDangerSoft, colDangerText,
					func() { confirmAction(v, "stop") })
			}
			if running || failed {
				key := v.Name + "|restart"
				serviceActionButton("重启", "重启中…", busy, key,
					colWarningText, colWarningSoft, colWarningText,
					func() { confirmAction(v, "restart") })
			}
		})
	}

	toolDialogShell(panel, t, "服务管理", pctW(82), 90, func() {
		openLoad(load)

		// 工具栏：状态筛选胶囊 + 搜索 + 数量 + 更新时间 + 刷新
		dlgToolbar(func() {
			dlgToolbarMain(func() {
				sum := func() serviceSummary { return summarizeServices(items.Get()) }
				serviceStateFilterChip("全部", stateFilter, "all", func() int { return sum().total },
					colText, colMuted, colBorder)
				serviceStateFilterChip("运行中", stateFilter, "running", func() int { return sum().running },
					colAccentHover, colAccentSoft, colAccent)
				serviceStateFilterChip("已停止", stateFilter, "stopped", func() int { return sum().stopped },
					colTextMuted, colMuted, colTextMuted)
				serviceStateFilterChip("失败", stateFilter, "failed", func() int { return sum().failed },
					colDangerText, colDangerSoft, colDangerText)
				// 搜索框（带清除按钮）
				ui.Row().Style(s.Of(s.Grow(1), s.MinWidth(160), s.Height(34), s.Radius(8), s.Background(colSurface),
					s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(0, 8), s.Gap(6), s.Align(s.Center))).Children(func() {
					icon("search", 14, colTextMuted)
					ui.TextInput(keyword).Placeholder("搜索服务名、地址、描述…").
						Style(s.Of(s.Grow(1), s.MinWidth(0), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0)))
					ui.Show(func() bool { return keyword.Get() != "" }, func() {
						ui.Box().Label("清除搜索").Style(s.Of(s.Width(20), s.Height(20), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
							s.Cursor(s.CursorPointer), s.Background(colMuted))).Tooltip("清除搜索").OnClick(func() {
							keyword.Set("")
						}).Children(func() {
							icon("close", 11, colTextMuted)
						})
					})
				})
			})
			ui.Dynamic(func() {
				ui.Textf("%d / %d", len(shown.Get()), len(items.Get())).
					Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.NoWrap(true)))
			})
			ui.Dynamic(func() {
				if u := updated.Get(); u != "" {
					ui.Text(u).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.NoWrap(true)))
				}
			})
		})

		// 刷新失败提示条（保留旧数据）
		ui.Show(func() bool { return errMsg.Get() != "" && len(items.Get()) > 0 }, func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Radius(8), s.Align(s.Center),
				s.Background(colDangerSoft), s.BorderWidth(1), s.BorderColor(colDangerText))).Children(func() {
				icon("warning", 15, colDangerText)
				ui.Text("刷新失败："+errMsg.Get()).Style(s.Of(s.FontSize(12), s.TextColor(colDangerText), s.Grow(1)))
				coloredToolButton("重试", colDangerText, colSurface, colDangerText, load)
			})
		})

		// 进行中提示条
		ui.Show(func() bool { return busy.Get() != "" }, func() {
			name := strings.SplitN(busy.Get(), "|", 2)[0]
			action := ""
			if parts := strings.SplitN(busy.Get(), "|", 2); len(parts) == 2 {
				action = serviceActionLabel(parts[1])
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Radius(8), s.Align(s.Center),
				s.Background(colInfoSoft), s.BorderWidth(1), s.BorderColor(colInfoBorder))).Children(func() {
				ui.Spinner()
				ui.Text("正在" + action + "服务「" + name + "」…").Style(s.Of(s.FontSize(12), s.TextColor(colInfoText)))
			})
		})

		// 内容区
		dlgTableWrap(func() {
			// 首次加载骨架屏
			ui.Show(func() bool { return loading.Get() && len(items.Get()) == 0 }, func() {
				serviceSkeleton()
			})
			// 加载失败且无数据
			ui.Show(func() bool { return !loading.Get() && errMsg.Get() != "" && len(items.Get()) == 0 }, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24))).Children(func() {
					icon("warning", 34, colDangerText)
					ui.Text("获取服务列表失败").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText)))
					ui.Text(errMsg.Get()).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.TextAlign(s.Center)))
					dlgPrimaryButton("重试", load)
				})
			})
			// 无任何服务
			ui.Show(func() bool { return !loading.Get() && errMsg.Get() == "" && len(items.Get()) == 0 }, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24))).Children(func() {
					icon("setting", 34, colTextMuted)
					ui.Text("未获取到服务").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText)))
					ui.Text("当前服务器未返回可管理的 systemd 服务").Style(subtleSt)
					dlgPrimaryButton("刷新", load)
				})
			})
			// 筛选无结果
			ui.Show(func() bool { return len(items.Get()) > 0 && len(shown.Get()) == 0 }, func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24))).Children(func() {
					icon("search", 34, colTextMuted)
					ui.Text("没有匹配的服务").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText)))
					ui.Text("尝试调整状态筛选或搜索关键字").Style(subtleSt)
					dlgDefaultButton("清除筛选", func() {
						keyword.Set("")
						stateFilter.Set("all")
					})
				})
			})
			// 数据表格（排序/筛选/搜索时原地更新，保持滚动位置）
			ui.Show(func() bool { return len(shown.Get()) > 0 }, func() {
				cols := []ui.TableColumn{
					{Title: "服务名", Width: 0, MinWidth: 190, Sortable: true},
					{Title: "服务地址", Width: 0, MinWidth: 220, Sortable: true},
					{Title: "描述", Width: 0, MinWidth: 180},
					{Title: "状态", Width: 120, Sortable: true},
					{Title: "操作", Width: 210, Align: s.Center},
				}
				ui.Table(shown, func(v serviceItem) string { return v.Name + "|" + v.Address }, cols, func(v serviceItem, col int) {
					switch col {
					case 0:
						ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.MinWidth(0))).Children(func() {
							ui.Text(func() string {
								if v.Name == "" {
									return "—"
								}
								return v.Name
							}()).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText), s.SingleLine(true))).
								Tooltip(v.Name)
							if v.Name != "" {
								copyChip(app, v.Name)
							}
						})
					case 1:
						ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center), s.MinWidth(0))).Children(func() {
							addr := strings.TrimSpace(v.Address)
							if !copyableServiceValue(addr) {
								ui.Text("—").Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
								return
							}
							ui.Box().Style(s.Of(s.Padding(3, 7), s.Radius(5), s.Background(colCodeBG),
								s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
								ui.Text(addr).Style(s.Of(s.FontSize(11), s.TextColor(colText), s.SingleLine(true)))
							})
							copyChip(app, addr)
						})
					case 2:
						desc := strings.TrimSpace(v.Description)
						if desc == "" {
							desc = "—"
						}
						ui.Text(desc).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true))).Tooltip(desc)
					case 3:
						ui.Row().Style(s.Of(s.Align(s.Center), s.Justify(s.Start))).Children(func() {
							serviceStatePill(v)
						})
					case 4:
						actionButtons(v)
					}
				}).Sort(sortSig).RowHeight(52).Select(selected).OnActivate(func(v serviceItem) {
					c := v
					detail.Set(&c)
				}).RowLabel(func(v serviceItem) string { return v.Name + " " + v.Description }).Label("服务列表")
			})
		})
	}, func() {
		dlgDefaultButton("刷新", load)
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})

	// 服务详情窗口（双击行或回车打开）
	ui.DialogFor(detail, func(v *serviceItem, panel ui.Element) {
		if v == nil {
			return
		}
		panel.Style(s.Of(s.Width(s.Percent(52)), s.MaxWidth(s.Percent(92)), s.MinWidth(480), s.Padding(0), s.Gap(0),
			s.Radius(12), s.Overflow(s.Clip), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
			s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Text("服务详情").Style(titleSt)
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(14), s.Overflow(s.Scroll))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
				ui.Text(v.Name).Style(s.Of(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(colText)))
				serviceStatePill(*v)
				ui.Spacer()
				copyChip(app, v.Name)
			})
			serviceDetailRow(app, "服务名称", v.Name)
			serviceDetailRow(app, "服务地址", v.Address)
			serviceDetailRow(app, "运行状态", strings.TrimSpace(v.State))
			serviceDetailRow(app, "子状态", v.SubState)
			serviceDetailRow(app, "管理器", v.Manager)
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
				ui.Text("描述").Style(labelSt)
				ui.Text(func() string {
					if strings.TrimSpace(v.Description) == "" {
						return "—"
					}
					return v.Description
				}()).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.LineHeight(1.6)))
			})
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
				actionButtons(*v)
			})
			dlgPrimaryButton("关闭", func() { detail.Set(nil) })
		})
	})
}

// serviceDetailRow 详情键值行。
func serviceDetailRow(app *App, label, value string) ui.Element {
	val := strings.TrimSpace(value)
	show := val
	canCopy := copyableServiceValue(val)
	if !canCopy {
		show = "—"
	}
	return ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 14), s.Gap(10), s.Align(s.Center), s.Radius(8),
		s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSidebar))).Children(func() {
		ui.Text(label).Style(s.Of(s.Width(96), s.FontSize(12), s.TextColor(colTextMuted), s.NoWrap(true)))
		ui.Text(show).Style(s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(colText)))
		if canCopy {
			copyChip(app, val)
		}
	})
}
