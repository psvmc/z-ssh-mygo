package appui

import (
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toolDialogShell 工具对话框通用外壳：指定标题/宽度，body 填充内容，右下角关闭按钮。
func toolDialogShell(panel ui.Element, t *TerminalTab, title string, width dlgWidth, height float32, body func(), footer func()) {

	panel.Style(s.Of(width.attr(), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12),
		s.Overflow(s.Clip), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
	if height > 0 {
		panel.Style(s.Of(width.attr(), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12),
			s.Overflow(s.Clip), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG}), s.Height(s.Percent(height))))
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
		s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
		ui.Text(title).Style(titleSt)
	})
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16, 20), s.Gap(12))).Children(body)
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Align(s.Center), s.Justify(s.End),
		s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
		if footer != nil {
			footer()
		} else {
			dlgDefaultButton("关闭", func() { t.dialogOpen.Set("") })
		}
	})
}

// renderToolDialog 按工具 ID 分派到专用对话框；未实现的回退到通用声明式对话框。
func renderToolDialog(app *App, t *TerminalTab, spec *toolSpec, panel ui.Element) {

	switch spec.ID {
	case "system-info":
		systemInfoDialog(app, t, panel)
	case "port-query":
		portQueryDialog(app, t, panel)
	case "process-manage":
		processManageDialog(app, t, panel)
	case "service-list":
		serviceManageDialog(app, t, panel)
	case "ip-list":
		ipListDialog(app, t, panel)
	case "dir-usage":
		dirUsageDialog(app, t, panel)
	case "command-history":
		commandHistoryDialog(app, t, panel)
	case "journal-log":
		journalLogDialog(app, t, panel)
	case "network-diag":
		networkDiagDialog(app, t, panel)
	case "monitor":
		serverMonitorDialog(app, t, panel)
	case "time-sync":
		timeSyncDialog(app, t, panel)
	case "memory-diagnose":
		memoryDiagnoseDialog(app, t, panel)
	case "crontab":
		crontabManageDialog(app, t, panel)
	case "firewall":
		firewallManageDialog(app, t, panel)
	case "docker":
		dockerManageDialog(app, t, panel)
	case "nginx-manage":
		nginxManageDialog(app, t, panel)
	case "disk-partition":
		partitionDialog(app, t, panel)
	case "disk-manage":
		diskManageDialog(app, t, panel)
	case "user-manage":
		userManageDialog(app, t, panel)
	case "shell-job-manage":
		shellJobManageDialog(app, t, panel)
	case "log-analysis":
		logAnalysisDialog(app, t, panel)
	default:
		genericToolDialog(app, t, spec, panel)
	}
}

// genericToolDialog 通用回退（声明式工具定义）。
func genericToolDialog(app *App, t *TerminalTab, spec *toolSpec, panel ui.Element) {

	panel.Style(s.Of(dialogSt, s.Width(s.Percent(88)), s.Height(s.Percent(86)), s.MaxWidth(1320)))
	ui.Row().Style(dialogHeaderSt).Children(func() {
		ui.Text(spec.Title).Style(titleSt)
		ui.Text("×").Style(s.Of(s.FontSize(18), s.TextColor(colTextMuted), s.Cursor(s.CursorPointer))).
			OnClick(func() { t.dialogOpen.Set("") })
	})
	ui.Column().Style(s.Of(dialogBodySt, s.Padding(16, 20), s.Gap(12))).Children(func() {
		toolDialogBody(app, t, spec)
	})
	ui.Row().Style(dialogFooterSt).Children(func() {
		dlgDefaultButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// sysInfo 系统信息条目。
type sysInfo struct {
	Hostname    string `json:"hostname"`
	OS          string `json:"os"`
	Kernel      string `json:"kernel"`
	Arch        string `json:"architecture"`
	CPUCount    int    `json:"cpu_count"`
	Load        string `json:"load_average"`
	Uptime      string `json:"uptime"`
	Timezone    string `json:"timezone"`
	MemoryTotal string `json:"memory_total"`
}

// systemInfoDialog 复刻 SystemInfoDialog：560px 信息列表。
func systemInfoDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	data := ui.NewSignal(sysInfo{})
	loading := ui.NewSignal(true)
	info := ui.NewSignal(false)
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool    `json:"success"`
				Data    sysInfo `json:"data"`
				Error   string  `json:"error"`
			}
			err := app.Client.Get(withQuery("/api/ssh/sysinfo", map[string]string{"session_id": sessionID}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					data.Set(resp.Data)
					info.Set(true)
				} else {
					info.Set(false)
				}
			})
		}()
	}
	toolDialogShell(panel, t, "系统信息", pxW(560), 0, func() {
		openLoad(load)
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Radius(8), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Background(colSurface), s.Overflow(s.Clip))).Children(func() {
			ui.Dynamic(func() {
				if loading.Get() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
						ui.Spinner()
						ui.Text("加载中…").Style(subtleSt)
					})
					return
				}
				if !info.Get() {
					dlgEmpty("暂无系统信息")
					return
				}
				d := data.Get()
				rows := []struct{ label, value string }{
					{"主机名", d.Hostname},
					{"操作系统", d.OS},
					{"内核版本", d.Kernel},
					{"系统架构", d.Arch},
					{"CPU 核心数", strconv.Itoa(d.CPUCount)},
					{"负载均衡", d.Load},
					{"运行时长", d.Uptime},
					{"时区", d.Timezone},
				}
				for _, r := range rows {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
						ui.Text(r.label).Style(s.Of(s.Width(140), s.Padding(10, 14), s.FontSize(13),
							s.FontWeight(s.Semibold), s.TextColor(colTextMuted), s.Background(colSidebar)))
						ui.Text(r.value).Style(s.Of(s.Grow(1), s.MinWidth(0), s.Padding(10, 14), s.FontSize(13), s.TextColor(colText)))
					})
				}
			})
		})
	}, func() {
		dlgDefaultButton("刷新", func() { load() })
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// portItem 端口条目。
type portItem struct {
	Protocol  string `json:"protocol"`
	Port      int    `json:"port"`
	LocalAddr string `json:"local_addr"`
	State     string `json:"state"`
	Process   string `json:"process"`
	PID       int    `json:"pid"`
}

// portQueryDialog 复刻 PortQueryDialog：72% 宽，协议筛选 + 搜索 + 表格。
func portQueryDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]portItem{}, nil)
	loading := ui.NewSignal(true)
	keyword := ui.NewSignal("")
	proto := ui.NewSignal("all")
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool       `json:"success"`
				Data    []portItem `json:"data"`
			}
			err := app.Client.Get(withQuery("/api/ssh/port-list", map[string]string{"session_id": sessionID}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					items.Set(resp.Data)
				}
			})
		}()
	}
	toolDialogShell(panel, t, "端口查询", pctW(72), 90, func() {
		openLoad(load)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
			dlgSelect(proto, []string{"all", "TCP", "UDP"}, []string{"全部", "TCP", "UDP"}, 120)
			dlgSearchInput(keyword, "搜索端口、协议、地址、状态、进程...", 0)
		})
		dlgTableWrap(func() {
			cols := []ui.TableColumn{
				{Title: "协议", Width: 90, Align: s.Center},
				{Title: "端口", Width: 100},
				{Title: "本地地址", Width: 0, MinWidth: 100},
				{Title: "进程", Width: 0, MinWidth: 140},
				{Title: "PID", Width: 90},
				{Title: "状态", Width: 120},
			}
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				list := items.Get()
				if len(list) == 0 {
					dlgEmpty("未获取到端口信息")
					return
				}
				q := strings.ToLower(strings.TrimSpace(keyword.Get()))
				pf := proto.Get()
				shown := make([]portItem, 0, len(list))
				for _, it := range list {
					if pf != "all" && it.Protocol != pf {
						continue
					}
					if q != "" {
						hay := strings.ToLower(strings.Join([]string{it.Protocol, strconv.Itoa(it.Port), it.LocalAddr, it.State, it.Process}, " "))
						if !strings.Contains(hay, q) {
							continue
						}
					}
					shown = append(shown, it)
				}
				if len(shown) == 0 {
					dlgEmpty("没有匹配的端口")
					return
				}
				ui.Table(shown, func(v portItem) string {
					return v.Protocol + ":" + strconv.Itoa(v.Port) + ":" + v.LocalAddr
				}, cols, func(v portItem, col int) {
					switch col {
					case 0:
						fg, bg := colInfoText, colInfoSoft
						if v.Protocol == "UDP" {
							fg, bg = colWarningText, colWarningSoft
						}
						dlgTag(v.Protocol, fg, bg)
					case 1:
						ui.Text(strconv.Itoa(v.Port)).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 2:
						ui.Text(v.LocalAddr).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true)))
					case 3:
						ui.Text(v.Process).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true)))
					case 4:
						pid := "-"
						if v.PID > 0 {
							pid = strconv.Itoa(v.PID)
						}
						ui.Text(pid).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 5:
						ui.Text(v.State).Style(s.Of(s.FontSize(12), s.TextColor(portStateColor(v.State))))
					}
				}).Label("端口列表")
			})
		})
	}, func() {
		dlgDefaultButton("刷新", func() { load() })
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

func portStateColor(state string) s.Color {
	switch strings.ToUpper(state) {
	case "LISTEN", "LISTENING":
		return colAccentHover
	case "ESTABLISHED", "ESTAB":
		return colInfoText
	case "TIME_WAIT", "CLOSE_WAIT":
		return colWarningText
	default:
		return colTextMuted
	}
}

// procItem 进程条目。
type procItem struct {
	PID        int     `json:"pid"`
	User       string  `json:"user"`
	Name       string  `json:"name"`
	CPUPercent float64 `json:"cpu_percent"`
	MemoryMB   float64 `json:"memory_mb"`
	State      string  `json:"state"`
	Command    string  `json:"command"`
}

// processManageDialog 复刻 ProcessManageDialog：88% 宽、排序 + 搜索 + 表格 + 结束/强杀。
func processManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]procItem{}, nil)
	loading := ui.NewSignal(true)
	keyword := ui.NewSignal("")
	sortBy := ui.NewSignal("cpu")
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool       `json:"success"`
				Data    []procItem `json:"data"`
			}
			err := app.Client.Get(withQuery("/api/ssh/process-list", map[string]string{
				"session_id": sessionID, "sort": sortBy.Peek(), "limit": "150",
			}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					items.Set(resp.Data)
				}
			})
		}()
	}
	toolDialogShell(panel, t, "进程管理", pctW(88), 90, func() {
		openLoad(load)
		dlgToolbar(func() {
			dlgToolbarMain(func() {
				dlgSelect(sortBy, []string{"memory", "cpu"}, []string{"按内存排序", "按 CPU 排序"}, 140)
				dlgSearchInput(keyword, "搜索 PID、用户、进程名...", 0)
			})
			ui.Dynamic(func() {
				ui.Textf("%d / %d", len(filterProcs(items.Get(), keyword.Get())), len(items.Get())).
					Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
			})
			dlgDefaultButton("刷新", func() { load() })
		})
		dlgTableWrap(func() {
			cols := []ui.TableColumn{
				{Title: "PID", Width: 80},
				{Title: "用户", Width: 100},
				{Title: "进程", Width: 0, MinWidth: 120},
				{Title: "CPU", Width: 80},
				{Title: "内存", Width: 90},
				{Title: "状态", Width: 72},
				{Title: "命令", Width: 0, MinWidth: 220},
				{Title: "操作", Width: 120, Align: s.Center},
			}
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				shown := filterProcs(items.Get(), keyword.Get())
				if len(shown) == 0 {
					dlgEmpty("暂无进程数据")
					return
				}
				ui.Table(shown, func(v procItem) int { return v.PID }, cols, func(v procItem, col int) {
					switch col {
					case 0:
						ui.Text(strconv.Itoa(v.PID)).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 1:
						ui.Text(v.User).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 2:
						ui.Text(v.Name).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true)))
					case 3:
						ui.Text(strconv.FormatFloat(v.CPUPercent, 'f', 2, 64) + "%").Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 4:
						ui.Text(formatSize(int64(v.MemoryMB * 1024 * 1024))).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 5:
						ui.Text(v.State).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
					case 6:
						ui.Text(v.Command).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true)))
					case 7:
						ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							coloredToolButton("结束", colDangerText, colSurface, colSurface, func() {
								killProc(app, t, v.PID, "TERM")
							})
							coloredToolButton("强杀", colDangerText, colSurface, colSurface, func() {
								killProc(app, t, v.PID, "KILL")
							})
						})
					}
				}).Label("进程列表")
			})
		})
	}, func() {
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

func filterProcs(list []procItem, kw string) []procItem {
	q := strings.ToLower(strings.TrimSpace(kw))
	if q == "" {
		return list
	}
	out := make([]procItem, 0, len(list))
	for _, p := range list {
		hay := strings.ToLower(strconv.Itoa(p.PID) + " " + p.User + " " + p.Name)
		if strings.Contains(hay, q) {
			out = append(out, p)
		}
	}
	return out
}

func killProc(app *App, t *TerminalTab, pid int, signal string) {
	sid := t.SessionID
	ask := ui.NewSignal(true)
	confirmDialog(ask, "确认结束进程", "确定结束进程 "+strconv.Itoa(pid)+" 吗？", "确定", func() {
		go func() {
			err := app.Client.Post("/api/ssh/process/kill", map[string]any{
				"session_id": sid, "pid": pid, "signal": signal,
			}, nil)
			app.postError(err)
			if err == nil {
				app.schedule(func() { toast("已发送信号 " + signal) })
			}
		}()
	})
}

// ipItem IP 条目。
type ipItem struct {
	Interface string `json:"interface"`
	Address   string `json:"address"`
	Family    string `json:"family"`
	IPType    string `json:"ip_type"`
}

// ipListDialog 复刻 IPListDialog：60% 宽，接口 / IP类型 / 协议 / IP 地址。
func ipListDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]ipItem{}, nil)
	loading := ui.NewSignal(true)
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool     `json:"success"`
				Data    []ipItem `json:"data"`
			}
			err := app.Client.Get(withQuery("/api/ssh/ip-list", map[string]string{"session_id": sessionID}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					items.Set(resp.Data)
				}
			})
		}()
	}
	toolDialogShell(panel, t, "当前服务器 IP 列表", pctW(60), 0, func() {
		openLoad(load)
		dlgTableWrap(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxHeight(420))).Children(func() {
				cols := []ui.TableColumn{
					{Title: "网卡", Width: 140},
					{Title: "IP类型", Width: 0, MinWidth: 120},
					{Title: "协议", Width: 100},
					{Title: "IP 地址", Width: 0, MinWidth: 200},
				}
				ui.Dynamic(func() {
					if loading.Get() {
						dlgEmpty("加载中…")
						return
					}
					list := items.Get()
					if len(list) == 0 {
						dlgEmpty("暂无 IP 信息")
						return
					}
					ui.Table(list, func(v ipItem) string { return v.Interface + "|" + v.Address }, cols, func(v ipItem, col int) {
						switch col {
						case 0:
							ui.Text(v.Interface).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
						case 1:
							tp := v.IPType
							if tp == "" {
								tp = inferIPType(v.Address)
							}
							fg, bg := colTextMuted, colMuted
							switch tp {
							case "公网":
								fg, bg = colAccentHover, colAccentSoft
							case "内网":
								fg, bg = colInfoText, colInfoSoft
							case "Docker":
								fg, bg = colPurpleText, colPurpleSoft
							}
							dlgTag(tp, fg, bg)
						case 2:
							ui.Text(v.Family).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
						case 3:
							ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
								ui.Text(v.Address).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
								copyChip(app, v.Address)
							})
						}
					}).Label("IP 列表")
				})
			})
		})
	}, func() {
		dlgDefaultButton("刷新", func() { load() })
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

func inferIPType(addr string) string {
	if strings.HasPrefix(addr, "172.17.") || strings.HasPrefix(addr, "172.18.") || strings.HasPrefix(addr, "172.19.") {
		return "Docker"
	}
	if strings.HasPrefix(addr, "10.") || strings.HasPrefix(addr, "192.168.") || strings.HasPrefix(addr, "172.") {
		return "内网"
	}
	if strings.HasPrefix(addr, "127.") {
		return "本机"
	}
	if strings.Contains(addr, ":") {
		return "IPv6"
	}
	return "公网"
}

// dirUsageItem 目录占用条目。
type dirUsageItem struct {
	Kind   string `json:"kind"`
	Path   string `json:"path"`
	Size   string `json:"size"`
	SizeKB int64  `json:"size_kb"`
}

// dirUsageDialog 复刻 DirUsageDialog：72% 宽、路径工具栏 + 分析 + 表格。
func dirUsageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]dirUsageItem{}, nil)
	loading := ui.NewSignal(false)
	pathInput := ui.NewSignal("/")
	totalKB := ui.NewSignal(int64(0))
	load := func() {
		p := strings.TrimSpace(pathInput.Peek())
		if p == "" {
			return
		}
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool           `json:"success"`
				Data    []dirUsageItem `json:"data"`
				TotalKB int64          `json:"total_kb"`
			}
			err := app.Client.Get(withQuery("/api/ssh/dir-usage", map[string]string{
				"session_id": sessionID, "path": p,
			}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					items.Set(resp.Data)
					totalKB.Set(resp.TotalKB)
				} else if err != nil {
					toast(err.Error())
				}
			})
		}()
	}
	toolDialogShell(panel, t, "目录占用分析", pctW(72), 90, func() {
		openLoad(load)
		dlgToolbar(func() {
			dlgToolbarMain(func() {
				dlgDefaultButton("上级", func() {
					cur := strings.TrimRight(pathInput.Peek(), "/")
					if i := strings.LastIndex(cur, "/"); i > 0 {
						pathInput.Set(cur[:i])
					} else {
						pathInput.Set("/")
					}
					load()
				})
				ui.TextInput(pathInput).Placeholder("目录路径，如 /root 或 /data").
					OnSubmit(func() { load() }).Style(s.Of(s.Grow(1), s.MinWidth(120)))
			})
			dlgPrimaryButton("分析", func() { load() })
			dlgDefaultButton("最大文件", func() { largestFiles(app, sessionID, pathInput.Peek()) })
			dlgDefaultButton("/root", func() { pathInput.Set("/root"); load() })
			dlgDefaultButton("/data", func() { pathInput.Set("/data"); load() })
		})
		dlgTableWrap(func() {
			cols := []ui.TableColumn{
				{Title: "#", Width: 50},
				{Title: "类型", Width: 72},
				{Title: "名称", Width: 0, MinWidth: 140},
				{Title: "占用", Width: 120},
				{Title: "占比", Width: 160},
				{Title: "操作", Width: 148},
			}
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("分析中…")
					return
				}
				list := items.Get()
				if len(list) == 0 {
					dlgEmpty("暂无数据，输入路径后点击分析")
					return
				}
				total := totalKB.Get()
				ui.Table(list, func(v dirUsageItem) string { return v.Path }, cols, func(v dirUsageItem, col int) {
					switch col {
					case 0:
						ui.Text(strconv.Itoa(rowNumber(list, v.Path))).Style(subtleSt)
					case 1:
						if v.Kind == "file" {
							dlgTag("文件", colInfoText, colInfoSoft)
						} else {
							dlgTag("目录", colAccentHover, colAccentSoft)
						}
					case 2:
						ui.Text(func() string {
							parts := strings.Split(strings.TrimRight(v.Path, "/"), "/")
							if len(parts) > 0 && parts[len(parts)-1] != "" {
								return parts[len(parts)-1]
							}
							return v.Path
						}()).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true)))
					case 3:
						ui.Text(v.Size).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 4:
						pct := float32(0)
						if total > 0 {
							kb := v.SizeKB

							pct = float32(kb) * 100 / float32(total)
						}
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
							ui.Box().Style(s.Of(s.Grow(1), s.Height(6), s.Radius(3), s.Background(colBorder))).Children(func() {
								ui.Box().Style(s.Of(s.Width(s.Percent(pct)), s.Height(6), s.Radius(3), s.Background(colAccent)))
							})
							ui.Textf("%.1f%%", pct).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
						})
					case 5:
						ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center))).Children(func() {
							toolButton("复制", func() {
								if c := ui.Current(); c != nil {
									c.WriteClipboard(v.Path)
								}
								app.schedule(func() { toast("路径已复制") })
							})
							if v.Kind != "file" {
								toolButton("进入", func() {
									pathInput.Set(v.Path)
									load()
								})
							}
						})
					}
				}).Label("目录占用")
			})
		})
	}, func() {
		dlgDefaultButton("刷新", func() { load() })
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

func rowNumber(list []dirUsageItem, key string) int {
	for i, v := range list {
		if v.Path == key {
			return i + 1
		}
	}
	return 0
}

// commandHistoryItem 历史命令条目。
type commandHistoryItem struct {
	Command    string `json:"command"`
	Timestamp  string `json:"timestamp"`
	ExecutedAt string `json:"executed_at"`
}

// commandHistoryDialog 复刻 CommandHistoryDialog：78% 宽、搜索 + 表格 + 重放。
func commandHistoryDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]commandHistoryItem{}, nil)
	loading := ui.NewSignal(true)
	keyword := ui.NewSignal("")
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool                 `json:"success"`
				Items   []commandHistoryItem `json:"items"`
			}
			err := app.Client.Get(withQuery("/api/ssh/command-history", map[string]string{"session_id": sessionID}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					items.Set(resp.Items)
				}
			})
		}()
	}
	toolDialogShell(panel, t, "历史命令", pctW(78), 90, func() {
		openLoad(load)
		dlgToolbar(func() {
			dlgToolbarMain(func() {
				dlgSearchInput(keyword, "搜索命令...", 0)
			})
			dlgDefaultButton("刷新", func() { load() })
		})
		dlgTableWrap(func() {
			cols := []ui.TableColumn{
				{Title: "命令", Width: 0, MinWidth: 320},
				{Title: "操作", Width: 110, Align: s.Center},
			}
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				list := items.Get()
				q := strings.ToLower(strings.TrimSpace(keyword.Get()))
				shown := make([]commandHistoryItem, 0, len(list))
				for _, it := range list {
					if q == "" || strings.Contains(strings.ToLower(it.Command), q) {
						shown = append(shown, it)
					}
				}
				if len(shown) == 0 {
					dlgEmpty("暂无历史命令")
					return
				}
				ui.Table(shown, func(v commandHistoryItem) string { return v.Command }, cols, func(v commandHistoryItem, col int) {
					switch col {
					case 0:
						ui.Text(v.Command).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true)))
					case 1:
						ui.Row().Style(s.Of(s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							toolButton("重新执行", func() {
								t.runCommand(v.Command)
								t.dialogOpen.Set("")
							})
						})
					}
				}).OnActivate(func(v commandHistoryItem) {
					t.runCommand(v.Command)
					t.dialogOpen.Set("")
				}).Label("历史命令")
			})
		})
	}, func() {
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// journalLogDialog 复刻 JournalLogDialog：85% 宽、单位/级别/时间工具栏 + 输出框。
func journalLogDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	loading := ui.NewSignal(false)
	unit := ui.NewSignal("")
	priority := ui.NewSignal("all")
	since := ui.NewSignal("")
	logText := ui.NewSignal("")
	load := func() {
		app.schedule(func() { loading.Set(true) })
		q := map[string]string{"session_id": sessionID, "lines": "200"}
		if v := strings.TrimSpace(unit.Peek()); v != "" {
			q["unit"] = v
		}
		if v := priority.Peek(); v != "" && v != "all" {
			q["priority"] = v
		}
		if v := since.Peek(); v != "" {
			q["since"] = v
		}
		go func() {
			var resp struct {
				Success bool `json:"success"`
				Data    struct {
					Lines string `json:"lines"`
				} `json:"data"`
			}
			err := app.Client.Get(withQuery("/api/ssh/journal", q), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err != nil {
					toast(err.Error())
					return
				}
				logText.Set(resp.Data.Lines)
			})
		}()
	}
	toolDialogShell(panel, t, "系统日志", pctW(85), 90, func() {
		openLoad(load)
		dlgToolbar(func() {
			dlgToolbarMain(func() {
				ui.TextInput(unit).Placeholder("服务单元，如 nginx.service").
					OnSubmit(func() { load() }).Style(s.Of(s.Width(220)))
				dlgSelect(priority, []string{"all", "emerg", "alert", "crit", "err", "warning", "info", "debug"},
					[]string{"全部级别", "emerg", "alert", "crit", "err", "warning", "info", "debug"}, 140)
				dlgSelect(since, []string{"", "1 hour ago", "24 hours ago", "7 days ago"},
					[]string{"最近 200 行", "最近 1 小时", "最近 24 小时", "最近 7 天"}, 150)
			})
			dlgPrimaryButton("加载", func() { load() })
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Radius(8),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colTermScreenBG), s.Overflow(s.Clip))).Children(func() {
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				if logText.Get() == "" {
					dlgEmpty("点击加载获取 journalctl 日志")
					return
				}
				ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 14))).Children(func() {
					ui.Text(logText).Style(s.Of(s.FontSize(12), s.Font("Consolas, monospace"), s.TextColor(colText), s.LineHeight(1.55)))
				})
			})
		})
	}, func() {
		dlgDefaultButton("复制", func() {
			if c := ui.Current(); c != nil && logText.Peek() != "" {
				c.WriteClipboard(logText.Peek())
				app.schedule(func() { toast("已复制") })
			}
		})
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// networkDiagDialog 复刻 NetworkDiagDialog：72% 宽、Ping/DNS/HTTP/路由 分段 + 输入 + 诊断 + 输出。
func networkDiagDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	tab := ui.NewSignal(0)
	labels := []string{"Ping", "DNS 解析", "HTTP 探测", "路由表"}
	actions := []string{"ping", "dns", "http", "routes"}
	target := ui.NewSignal("")
	dns := ui.NewSignal("")
	buttons := []string{"执行", "解析", "探测", "查看路由"}
	urlSignal := ui.NewSignal("")
	output := ui.NewSignal("")
	loading := ui.NewSignal(false)
	run := func() {
		act := actions[tab.Peek()]
		body := map[string]any{"session_id": sessionID, "action": act}
		if !strings.HasPrefix(act, "routes") {
			body["target"] = target.Peek()
		}
		if act == "dns" {
			body["target"] = dns.Peek()
		}
		if act == "http" {
			body["url"] = urlSignal.Peek()
		}
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool `json:"success"`
				Data    struct {
					Success bool   `json:"success"`
					Output  string `json:"output"`
				} `json:"data"`
			}
			err := app.Client.Post("/api/ssh/net-diag", body, &resp)
			app.schedule(func() {
				loading.Set(false)
				if actions[tab.Peek()] != act {
					return
				}
				if err != nil {
					output.Set("错误：" + err.Error())
					return
				}
				output.Set(resp.Data.Output)
			})
		}()
	}
	ui.Watch(tab.Get, func(int, int) { output.Set("") })
	dialogFrameSwitchTool(panel, "网络诊断", pctW(72), 80, tab, labels, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
			ui.DynamicOn(tab.Get, func(idx int) {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
					if idx == 2 {
						ui.TextInput(urlSignal).Placeholder("URL，如 https://example.com").
							OnSubmit(func() { run() }).Style(s.Grow(1))
					} else if idx == 1 {
						ui.TextInput(dns).Placeholder("域名，如 www.baidu.com").OnSubmit(run).Style(s.Grow(1))
					} else if idx == 3 {
						ui.Text("查看当前服务器的 IP 路由表").Style(labelSt)
						ui.Spacer()
					} else {
						ui.TextInput(target).Placeholder("主机或 IP，如 223.5.5.5").
							OnSubmit(func() { run() }).Style(s.Grow(1))
					}
					dlgPrimaryButton(buttons[idx], run).Disabled(loading.Get)
				})
			})
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(12, 14), s.Radius(8),
				s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colTermScreenBG), s.Overflow(s.Scroll))).Children(func() {
				ui.Dynamic(func() {
					if loading.Get() {
						ui.Text("诊断中…").Style(subtleSt)
						return
					}
					if output.Get() == "" {
						ui.Text("点击「" + buttons[tab.Get()] + "」执行").Style(subtleSt)
						return
					}
					ui.Text(output).Style(s.Of(s.FontSize(12), s.Font("Consolas, monospace"), s.TextColor(colText), s.LineHeight(1.55)))
				})
			})
		})
	}, func() {
		dlgDefaultButton("复制结果", func() { ui.Current().WriteClipboard(output.Peek()); toast("已复制") }).Disabled(func() bool { return output.Get() == "" })
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// monitorData 资源监控数据。
type monitorData struct {
	CPU struct {
		UsagePercent float64 `json:"usage_percent"`
	} `json:"cpu"`
	Memory struct {
		UsagePercent float64 `json:"usage_percent"`
		UsedMB       float64 `json:"used_mb"`
		TotalMB      float64 `json:"total_mb"`
		FreeMB       float64 `json:"free_mb"`
	} `json:"memory"`
	Disks []struct {
		MountedOn    string  `json:"mounted_on"`
		Filesystem   string  `json:"filesystem"`
		UsagePercent float64 `json:"usage_percent"`
		UsedMB       float64 `json:"used_mb"`
		SizeMB       float64 `json:"size_mb"`
		AvailMB      float64 `json:"avail_mb"`
	} `json:"disks"`
	TopCPU []struct {
		Name       string  `json:"name"`
		Command    string  `json:"command"`
		CPUPercent float64 `json:"cpu_percent"`
		MemoryMB   float64 `json:"memory_mb"`
	} `json:"top_cpu_processes"`
	TopMem []struct {
		Name       string  `json:"name"`
		Command    string  `json:"command"`
		CPUPercent float64 `json:"cpu_percent"`
		MemoryMB   float64 `json:"memory_mb"`
	} `json:"top_memory_processes"`
}

// serverMonitorDialog 复刻 ServerMonitorDialog：90% 宽、总览/内存排行/CPU 排行分段。
func serverMonitorDialog(app *App, t *TerminalTab, panel ui.Element) {
	tab := ui.NewSignal(0)
	data := ui.NewSignalFunc(monitorData{}, nil)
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
		stamp.Set("刷新中…")
		go func() {
			var resp struct{ Data monitorData }
			err := app.Client.Get(withQuery("/api/ssh/monitor", map[string]string{"session_id": sid}), &resp)
			app.schedule(func() {
				running = false
				if closed {
					return
				}
				loading.Set(false)
				if err == nil {
					data.Set(resp.Data)
					stamp.Set("自动刷新 · " + time.Now().Format("15:04:05"))
				} else {
					stamp.Set(err.Error())
				}
				timer = time.AfterFunc(5*time.Second, func() { app.schedule(load) })
			})
		}()
	}
	dialogFrameSwitchTool(panel, "服务器监控", pctW(90), 88, tab, []string{"总览", "内存占用排行", "CPU占用排行"}, func() {
		ui.Dynamic(func() {
			idx := tab.Get()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Overflow(s.Scroll))).Children(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				d := data.Get()
				switch idx {
				case 0:
					ui.Text("CPU").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
					monitorBar(d.CPU.UsagePercent, "")
					ui.Text("内存").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
					monitorBar(d.Memory.UsagePercent, "已用 "+formatSize(int64(d.Memory.UsedMB*1024*1024))+
						" / 共 "+formatSize(int64(d.Memory.TotalMB*1024*1024))+
						"（空闲 "+formatSize(int64(d.Memory.FreeMB*1024*1024))+"）")
					ui.Text("磁盘").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
					for _, disk := range d.Disks {
						ui.Text(disk.MountedOn + "  (" + disk.Filesystem + ")").Style(s.Of(s.FontSize(13), s.TextColor(colText)))
						monitorBar(disk.UsagePercent, "已用 "+formatSize(int64(disk.UsedMB*1024*1024))+
							" / 共 "+formatSize(int64(disk.SizeMB*1024*1024))+
							"（可用 "+formatSize(int64(disk.AvailMB*1024*1024))+"）")
					}
				case 1:
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
						if len(d.TopMem) == 0 {
							dlgEmpty("暂无进程数据")
						}
						for _, p := range d.TopMem {
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 10), s.Radius(8), s.BorderWidth(1),
								s.BorderColor(colBorder), s.Background(colSurface), s.Gap(10), s.Align(s.Center))).Children(func() {
								ui.Text(p.Name).Style(s.Of(s.Grow(1), s.FontSize(13), s.TextColor(colText), s.SingleLine(true)))
								ui.Text(p.Command).Style(s.Of(subtleSt, s.SingleLine(true), s.MaxWidth(360))).Tooltip(p.Command)
								if p.Command != "" {
									toolLink("复制命令", colInfoText, func() { ui.Current().WriteClipboard(p.Command); toast("已复制") })
								}
								ui.Text(formatSize(int64(p.MemoryMB * 1024 * 1024))).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colInfoText)))
							})
						}
					})
				case 2:
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
						if len(d.TopCPU) == 0 {
							dlgEmpty("暂无进程数据")
						}
						for _, p := range d.TopCPU {
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 10), s.Radius(8), s.BorderWidth(1),
								s.BorderColor(colBorder), s.Background(colSurface), s.Gap(10), s.Align(s.Center))).Children(func() {
								ui.Text(p.Name).Style(s.Of(s.Grow(1), s.FontSize(13), s.TextColor(colText), s.SingleLine(true)))
								ui.Text(p.Command).Style(s.Of(subtleSt, s.SingleLine(true), s.MaxWidth(360))).Tooltip(p.Command)
								if p.Command != "" {
									toolLink("复制命令", colInfoText, func() { ui.Current().WriteClipboard(p.Command); toast("已复制") })
								}
								ui.Textf("%.1f%%", p.CPUPercent).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colWarningText)))
							})
						}
					})
				}
			})
		})
	}, func() {
		ui.Text(stamp).Style(subtleSt)
		ui.Spacer()
		dlgDefaultButton("刷新", func() { load() })
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
	openLoad(load)
}

func monitorBar(pct float64, detail string) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	fg := colAccent
	if pct >= 90 {
		fg = colDangerText
	} else if pct >= 70 {
		fg = colWarningText
	}
	ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(18), s.Radius(9), s.Background(colBorder), s.Overflow(s.Clip))).Children(func() {
		ui.Box().Style(s.Of(s.Width(s.Percent(float32(pct))), s.Height(18), s.Background(fg)))
	})
	if detail != "" {
		ui.Text(detail).Style(subtleSt)
	}
}

// timeSyncInfo 时间同步信息。
type timeSyncInfo struct {
	RTC        string   `json:"rtc_in_local_tz"`
	Offset     int64    `json:"local_vs_server_offset_sec"`
	Raw        string   `json:"raw_timedatectl"`
	Tracking   string   `json:"raw_tracking"`
	LocalTime  string   `json:"local_time"`
	UTCTime    string   `json:"utc_time"`
	Timezone   string   `json:"timezone"`
	NTPEnabled string   `json:"ntp_enabled"`
	NTPSynced  string   `json:"ntp_synced"`
	NTPService string   `json:"ntp_service"`
	NTPServers string   `json:"ntp_servers"`
	LastOffset string   `json:"last_offset"`
	TimeZones  []string `json:"timezones"`
}

// timeSyncDialog 复刻 TimeSyncDialog：82% 宽、当前时间/时区/NTP 区块。
func timeSyncDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	info := ui.NewSignalFunc(timeSyncInfo{}, nil)
	loading := ui.NewSignal(true)
	tz := ui.NewSignal("")
	ntpServer := ui.NewSignal("pool.ntp.org")
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool `json:"success"`
				timeSyncInfo
			}
			err := app.Client.Post("/api/ssh/time/info", map[string]any{"session_id": sessionID}, &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					info.Set(resp.timeSyncInfo)
					if resp.Timezone != "" {
						tz.Set(resp.Timezone)
					}
				}
			})
		}()
	}
	act := func(path string, body map[string]any, okMsg string) {
		body["session_id"] = sessionID
		go func() {
			err := app.Client.Post(path, body, nil)
			app.postError(err)
			if err == nil {
				app.schedule(func() {
					toast(okMsg)
					load()
				})
			}
		}()
	}
	toolDialogShell(panel, t, "系统时间 / 时区 / NTP", pctW(82), 90, func() {
		openLoad(load)
		ui.Dynamic(func() {
			if loading.Get() {
				dlgEmpty("加载中…")
				return
			}
			d := info.Get()
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(14))).Children(func() {
				// 当前时间
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14), s.Gap(6), s.Radius(10), s.BorderWidth(1),
					s.BorderColor(colBorder), s.Background(colSurface))).Children(func() {
					ui.Text("远程本地时间").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
					ui.Text("本地时间：" + d.LocalTime).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					ui.Text("UTC 时间：" + d.UTCTime).Style(subtleSt)
					ui.Text("时区：" + d.Timezone).Style(subtleSt)
					ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
						ui.Textf("与本机时钟偏差 %+d 秒    RTC 使用本地时区 %s", d.Offset, d.RTC).Style(subtleSt)
						dlgDefaultButton("timedatectl", func() { toolResult("timedatectl", d.Raw+"\n"+d.Tracking) })
						dlgDefaultButton("手动设时间", func() {
							open := ui.NewSignal(true)
							dt := ui.NewSignal("")
							modalDialog(open, "手动设时间", 440, func() { field("日期时间", dt, "YYYY-MM-DD HH:MM:SS") }, func() {
								dlgDefaultButton("取消", func() { open.Set(false) })
								dlgPrimaryButton("确定", func() {
									value := strings.TrimSpace(dt.Peek())
									if _, err := time.Parse(time.DateTime, value); err != nil {
										toast("日期时间格式应为 YYYY-MM-DD HH:MM:SS")
										return
									}
									act("/api/ssh/time/set-datetime", map[string]any{"date_time": value}, "系统时间已设置")
									open.Set(false)
								})
							})
						}).Disabled(func() bool { return d.NTPEnabled == "yes" }).Tooltip("手动设置系统时间前需先关闭 NTP")
						dlgPrimaryButton("立即校时", func() { act("/api/ssh/time/sync", map[string]any{}, "同步成功") })
					})
				})
				// 时区设置
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Radius(10), s.BorderWidth(1),
					s.BorderColor(colBorder), s.Background(colSurface))).Children(func() {
					ui.Text("系统时区").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
						ui.TextInput(tz).Placeholder("如 Asia/Shanghai").Style(s.Grow(1))
						dlgPrimaryButton("保存时区", func() {
							act("/api/ssh/time/set-timezone", map[string]any{"timezone": tz.Peek()}, "时区已更新")
						})
					})
				})
				// NTP 设置
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Radius(10), s.BorderWidth(1),
					s.BorderColor(colBorder), s.Background(colSurface))).Children(func() {
					ui.Text("NTP 自动校时").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
					ntpState := "未启用"
					fg := colDangerText
					if d.NTPEnabled == "unknown" || d.NTPEnabled == "" {
						ntpState = "未知"
					}
					if d.NTPEnabled == "yes" {
						ntpState = "已启用"
						fg = colAccentHover
					}
					ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center))).Children(func() {
						ui.Text("状态：" + ntpState).Style(s.Of(s.FontSize(13), s.TextColor(fg)))
						ui.Text("服务：" + d.NTPService).Style(subtleSt)
						ui.Text("同步：" + d.NTPSynced + "  " + d.NTPServers).Style(subtleSt)
					})
					ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center))).Children(func() {
						ui.TextInput(ntpServer).Placeholder("NTP 服务器").Style(s.Grow(1))
						dlgPrimaryButton("一键部署 / 启用", func() {
							act("/api/ssh/time/setup-ntp", map[string]any{"server": ntpServer.Peek()}, "NTP 配置成功")
						})
						dlgDefaultButton("启用", func() {
							act("/api/ssh/time/set-ntp", map[string]any{"enabled": true}, "已启用 NTP")
						})
						dlgDefaultButton("停用", func() {
							act("/api/ssh/time/set-ntp", map[string]any{"enabled": false}, "已停用 NTP")
						})
					})
				})
			})
		})
	}, func() {
		dlgDefaultButton("刷新", func() { load() })
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// memoryOverview 内存概览。
type memoryOverview struct {
	TotalMB      float64 `json:"total_mb"`
	UsedMB       float64 `json:"used_mb"`
	FreeMB       float64 `json:"free_mb"`
	AvailableMB  float64 `json:"available_mb"`
	BuffCacheMB  float64 `json:"buff_cache_mb"`
	UsagePercent float64 `json:"usage_percent"`
	SwapTotalMB  float64 `json:"swap_total_mb"`
	SwapUsedMB   float64 `json:"swap_used_mb"`
	SwapPercent  float64 `json:"swap_percent"`
}

// memoryDiagnoseDialog 复刻 MemoryDiagnoseDialog：88% 宽、OOM/Swap/Top10/原始 分段。
func memoryDiagnoseDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	tab := ui.NewSignal(0)
	labels := []string{"OOM 事件", "Swap 明细", "内存占用 Top 10", "原始数据"}
	overview := ui.NewSignal(memoryOverview{})
	swappiness := ui.NewSignal(0)
	oom := ui.NewSignalFunc([]map[string]any{}, nil)
	swaps := ui.NewSignalFunc([]map[string]any{}, nil)
	top := ui.NewSignalFunc([]map[string]any{}, nil)
	rawFree := ui.NewSignal("")
	rawSwap := ui.NewSignal("")
	rawOOM := ui.NewSignal("")
	loading := ui.NewSignal(true)
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success    bool `json:"success"`
				Swappiness int
				Overview   memoryOverview   `json:"overview"`
				Swaps      []map[string]any `json:"swaps"`
				OOM        []map[string]any `json:"oom_events"`
				Top        []map[string]any `json:"top_memory"`
				RawFree    string           `json:"raw_free"`
				RawSwap    string           `json:"raw_swapon"`
				RawOOM     string           `json:"raw_oom"`
			}
			err := app.Client.Post("/api/ssh/memory/diagnose", map[string]any{"session_id": sessionID}, &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					overview.Set(resp.Overview)
					swappiness.Set(resp.Swappiness)
					oom.Set(resp.OOM)
					swaps.Set(resp.Swaps)
					top.Set(resp.Top)
					rawFree.Set(resp.RawFree)
					rawSwap.Set(resp.RawSwap)
					rawOOM.Set(resp.RawOOM)
				}
			})
		}()
	}
	act := func(path string, body map[string]any, ok string) {
		body["session_id"] = sessionID
		go func() {
			err := app.Client.Post(path, body, nil)
			app.postError(err)
			if err == nil {
				app.schedule(func() {
					toast(ok)
					load()
				})
			}
		}()
	}
	dialogFrameSwitchTool(panel, "内存 / Swap / OOM 排查", pctW(88), 88, tab, labels, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				ov := overview.Get()
				// 顶部概览条 + 操作
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(16), s.Radius(8), s.BorderWidth(1),
					s.BorderColor(colBorder), s.Background(colSurface), s.Align(s.Center))).Children(func() {
					ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
						ui.Textf("内存使用 %.1f%%", ov.UsagePercent).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
						ui.Textf("已用 %s / 共 %s（Buff/Cache %s）", formatSize(int64(ov.UsedMB*1048576)),
							formatSize(int64(ov.TotalMB*1048576)), formatSize(int64(ov.BuffCacheMB*1048576))).Style(subtleSt)
					})
					ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
						ui.Textf("Swap 使用 %.1f%%", ov.SwapPercent).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
						ui.Textf("已用 %s / 共 %s", formatSize(int64(ov.SwapUsedMB*1048576)), formatSize(int64(ov.SwapTotalMB*1048576))).Style(subtleSt)
					})
					ui.Spacer()
					ui.Column().Children(func() {
						ui.Text("可用内存 " + formatSize(int64(ov.AvailableMB*1048576))).Style(subtleSt)
						ui.Textf("swappiness  %d", swappiness.Get()).Style(subtleSt)
					})
					memoryActions(swappiness.Get(), act)
					dlgDefaultButton("刷新", func() { load() })
				})
				ui.DynamicOn(tab.Get, func(idx int) {
					switch idx {
					case 0:
						if len(oom.Get()) == 0 {
							dlgEmpty("暂无 OOM 事件")
							return
						}
						m := appuiTable(oom.Get(), []string{"time", "process", "pid", "detail"})
						ui.Table(m, rowKey, []ui.TableColumn{
							{Title: "时间", Width: 210}, {Title: "进程", Width: 130}, {Title: "PID", Width: 80}, {Title: "原始日志", Width: 0, MinWidth: 300},
						}, rowCell).Label("OOM 事件")
					case 1:
						if len(swaps.Get()) == 0 {
							dlgEmpty("暂无 Swap 设备")
							return
						}
						m := appuiTable(swaps.Get(), []string{"filename", "type", "size_mb", "used_mb", "priority"})
						for i, v := range swaps.Get() {
							for j, key := range []string{"size_mb", "used_mb"} {
								if n, ok := v[key].(float64); ok {
									m[i][strconv.Itoa(2+j)] = formatSize(int64(n * 1048576))
								}
							}
						}
						ui.Table(m, rowKey, []ui.TableColumn{
							{Title: "设备 / 文件", Width: 0, MinWidth: 180}, {Title: "类型", Width: 110}, {Title: "大小", Width: 110}, {Title: "已用", Width: 110}, {Title: "优先级", Width: 90},
						}, rowCell).Label("Swap 明细")
					case 2:
						if len(top.Get()) == 0 {
							dlgEmpty("暂无内存占用数据")
							return
						}
						m := appuiTable(top.Get(), []string{"name", "exe_path", "memory_mb", "memory_percent"})
						for i, v := range top.Get() {
							if m[i]["1"] == "" {
								m[i]["1"] = MapString(v, "command")
							}
							if n, ok := v["memory_mb"].(float64); ok {
								m[i]["2"] = formatSize(int64(n * 1048576))
							}
							if n, ok := v["memory_percent"].(float64); ok {
								m[i]["3"] = strconv.FormatFloat(n, 'f', 1, 64) + "%"
							}
						}
						ui.Table(m, rowKey, []ui.TableColumn{
							{Title: "进程", Width: 0, MinWidth: 180}, {Title: "路径", MinWidth: 180}, {Title: "内存", Width: 120}, {Title: "占比", Width: 100},
						}, rowCell).Label("内存占用 Top 10")
					case 3:
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(12), s.Radius(8),
							s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colTermScreenBG), s.Overflow(s.Scroll))).Children(func() {
							ui.Text("free -m\n" + rawFree.Get() + "\n\nswapon -s\n" + rawSwap.Get() + "\n\ndmesg / journalctl OOM\n" + rawOOM.Get()).
								Style(s.Of(s.FontSize(12), s.Font("Consolas, monospace"), s.TextColor(colText), s.LineHeight(1.55)))
						})
					}
				})
			})
		})
	}, func() {
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
	openLoad(load)
}

func appuiTable(rows []map[string]any, keys []string) []map[string]string {
	out := make([]map[string]string, 0, len(rows))
	for i, r := range rows {
		m := map[string]string{"__key": strconv.Itoa(i)}
		for col, k := range keys {
			m[k] = MapString(r, k)
			if values, ok := r[k].([]any); ok {
				var parts []string
				for _, v := range values {
					if text, ok := v.(string); ok {
						parts = append(parts, text)
					}
				}
				m[k] = strings.Join(parts, ", ")
			}
			m[strconv.Itoa(col)] = m[k]
		}
		out = append(out, m)
	}
	return out
}

func rowKey(m map[string]string) string { return m["__key"] }

func rowCell(m map[string]string, col int) { ui.Text(m[strconv.Itoa(col)]).Style(s.SingleLine(true)) }

// crontabItem 定时任务条目。
type crontabItem struct {
	LineNumber int    `json:"line_number"`
	Schedule   string `json:"schedule"`
	Command    string `json:"command"`
	User       string `json:"user"`
}

// crontabManageDialog 复刻 CrontabManageDialog：85% 宽、搜索 + 刷新/添加 + 表格。
func crontabManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]crontabItem{}, nil)
	loading := ui.NewSignal(true)
	keyword := ui.NewSignal("")
	addOpen := ui.NewSignal(false)
	newSchedule := ui.NewSignal("*/5 * * * *")
	newCommand := ui.NewSignal("")
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success  bool          `json:"success"`
				Crontabs []crontabItem `json:"crontabs"`
			}
			err := app.Client.Post("/api/ssh/crontab-list", map[string]any{"session_id": sessionID}, &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					items.Set(resp.Crontabs)
				}
			})
		}()
	}
	toolDialogShell(panel, t, "定时任务管理", pctW(85), 80, func() {
		openLoad(load)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
			dlgSearchInput(keyword, "搜索任务...", 0)
			dlgDefaultButton("刷新", func() { load() })
			dlgSuccessButton("+ 添加任务", func() { addOpen.Set(true) })
		})
		dlgTableWrap(func() {
			cols := []ui.TableColumn{
				{Title: "执行时间", Width: 160},
				{Title: "命令", Width: 0, MinWidth: 240},
				{Title: "用户", Width: 100},
				{Title: "操作", Width: 120, Align: s.Center},
			}
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				list := items.Get()
				if len(list) == 0 {
					dlgEmpty("暂无定时任务")
					return
				}
				q := strings.ToLower(strings.TrimSpace(keyword.Get()))
				shown := make([]crontabItem, 0, len(list))
				for _, it := range list {
					if q == "" || strings.Contains(strings.ToLower(it.Schedule+" "+it.Command), q) {
						shown = append(shown, it)
					}
				}
				if len(shown) == 0 {
					dlgEmpty("没有匹配的任务")
					return
				}
				ui.Table(shown, func(v crontabItem) int { return v.LineNumber }, cols, func(v crontabItem, col int) {
					switch col {
					case 0:
						dlgTag(v.Schedule, colPurpleText, colPurpleSoft)
					case 1:
						ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
							ui.Text(v.Command).Style(s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(colText), s.SingleLine(true)))
							copyChip(app, v.Command)
						})
					case 2:
						ui.Text(v.User).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
					case 3:
						ui.Row().Style(s.Of(s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							coloredToolButton("删除", colDangerText, colSurface, colSurface, func() {
								go func() {
									err := app.Client.Post("/api/ssh/crontab-delete", map[string]any{
										"session_id": sessionID, "line_number": v.LineNumber,
									}, nil)
									app.postError(err)
									if err == nil {
										app.schedule(func() {
											toast("已删除")
											load()
										})
									}
								}()
							})
						})
					}
				}).Label("定时任务")
			})
		})
		ui.Dialog(addOpen, func(panel ui.Element) {
			panel.Style(s.Of(s.Width(480), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Radius(12), s.Overflow(s.Clip),
				s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder)))
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 20), s.Background(colSidebar),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Align(s.Center))).Children(func() {
				ui.Text("添加定时任务").Style(titleSt)
			})
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(14))).Children(func() {
				formRow("Cron 表达式", func() {
					ui.TextInput(newSchedule).Placeholder("*/5 * * * *").Style(inputSt)
				})
				formRow("执行命令", func() {
					ui.TextInput(newCommand).Placeholder("命令内容").Style(inputSt)
				})
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Justify(s.End), s.Background(colSidebar),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
				dlgDefaultButton("取消", func() { addOpen.Set(false) })
				dlgPrimaryButton("添加", func() {
					go func() {
						err := app.Client.Post("/api/ssh/crontab-add", map[string]any{
							"session_id": sessionID, "schedule": newSchedule.Peek(), "command": newCommand.Peek(),
						}, nil)
						app.postError(err)
						if err == nil {
							app.schedule(func() {
								addOpen.Set(false)
								toast("已添加")
								load()
							})
						}
					}()
				})
			})
		})
	}, func() {
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// firewallRule 防火墙规则。
type firewallRule struct {
	Num         int    `json:"num"`
	Chain       string `json:"chain"`
	Target      string `json:"target"`
	Protocol    string `json:"protocol"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	Port        string `json:"port"`
	Extra       string `json:"extra"`
}

// firewallManageDialog 复刻 FirewallManageDialog：85% 宽、表/链筛选 + 搜索 + 刷新/添加 + 表格。
func firewallManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]firewallRule{}, nil)
	loading := ui.NewSignal(true)
	tableSel := ui.NewSignal("filter")
	chainSel := ui.NewSignal("all")
	keyword := ui.NewSignal("")
	addOpen := ui.NewSignal(false)
	newTable := ui.NewSignal("filter")
	newChain := ui.NewSignal("INPUT")
	newTarget := ui.NewSignal("ACCEPT")
	newProtocol := ui.NewSignal("tcp")
	newSource := ui.NewSignal("")
	newPort := ui.NewSignal("")
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool           `json:"success"`
				Rules   []firewallRule `json:"rules"`
			}
			err := app.Client.Post("/api/ssh/iptables-list", map[string]any{
				"session_id": sessionID, "table": tableSel.Peek(),
			}, &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					items.Set(resp.Rules)
				}
			})
		}()
	}
	toolDialogShell(panel, t, "防火墙规则管理", pctW(85), 80, func() {
		openLoad(load)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
			dlgSelect(tableSel, []string{"filter", "nat", "mangle"}, []string{"filter", "nat", "mangle"}, 110)
			dlgSelect(chainSel, []string{"all", "INPUT", "OUTPUT", "FORWARD"}, []string{"全部", "INPUT", "OUTPUT", "FORWARD"}, 120)
			dlgSearchInput(keyword, "搜索规则...", 0)
			dlgDefaultButton("刷新", func() { load() })
			dlgSuccessButton("+ 添加规则", func() { addOpen.Set(true) })
		})
		dlgTableWrap(func() {
			cols := []ui.TableColumn{
				{Title: "#", Width: 60},
				{Title: "链", Width: 100},
				{Title: "目标", Width: 100},
				{Title: "协议", Width: 80},
				{Title: "源地址", Width: 0, MinWidth: 140},
				{Title: "目标地址", Width: 0, MinWidth: 140},
				{Title: "端口", Width: 90},
				{Title: "操作", Width: 100, Align: s.Center},
			}
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				list := items.Get()
				if len(list) == 0 {
					dlgEmpty("暂无防火墙规则")
					return
				}
				q := strings.ToLower(strings.TrimSpace(keyword.Get()))
				cf := chainSel.Get()
				shown := make([]firewallRule, 0, len(list))
				for _, it := range list {
					if cf != "all" && it.Chain != cf {
						continue
					}
					if q != "" && !strings.Contains(strings.ToLower(it.Chain+" "+it.Target+" "+it.Protocol+" "+it.Source+" "+it.Destination+" "+it.Port), q) {
						continue
					}
					shown = append(shown, it)
				}
				if len(shown) == 0 {
					dlgEmpty("没有匹配的规则")
					return
				}
				ui.Table(shown, func(v firewallRule) string { return v.Chain + "|" + strconv.Itoa(v.Num) }, cols, func(v firewallRule, col int) {
					switch col {
					case 0:
						ui.Text(strconv.Itoa(v.Num)).Style(subtleSt)
					case 1:
						ui.Text(v.Chain).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 2:
						fg := colTextMuted
						switch v.Target {
						case "ACCEPT":
							fg = colAccentHover
						case "DROP", "REJECT":
							fg = colDangerText
						}
						ui.Text(v.Target).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(fg)))
					case 3:
						ui.Text(v.Protocol).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 4:
						ui.Text(v.Source).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.SingleLine(true)))
					case 5:
						ui.Text(v.Destination).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.SingleLine(true)))
					case 6:
						ui.Text(v.Port).Style(s.Of(s.FontSize(12), s.TextColor(colText)))
					case 7:
						ui.Row().Style(s.Of(s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							coloredToolButton("删除", colDangerText, colSurface, colSurface, func() {
								ask := ui.NewSignal(true)
								confirmDialog(ask, "确认删除", "确定删除该规则吗？", "删除", func() {
									go func() {
										err := app.Client.Post("/api/ssh/iptables-delete", map[string]any{
											"session_id": sessionID, "table": tableSel.Peek(),
											"chain": v.Chain, "rule_num": v.Num,
										}, nil)
										app.postError(err)
										if err == nil {
											app.schedule(func() {
												toast("已删除")
												load()
											})
										}
									}()
								})
							})
						})
					}
				}).Label("防火墙规则")
			})
		})
		ui.Dialog(addOpen, func(panel ui.Element) {
			panel.Style(s.Of(s.Width(460), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Radius(12), s.Overflow(s.Clip),
				s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder)))
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 20), s.Background(colSidebar),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Align(s.Center))).Children(func() {
				ui.Text("添加防火墙规则").Style(titleSt)
			})
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(12))).Children(func() {
				formRow("表", func() {
					dlgSelect(newTable, []string{"filter", "nat", "mangle"}, []string{"filter", "nat", "mangle"}, 160)
				})
				formRow("链", func() {
					dlgSelect(newChain, []string{"INPUT", "OUTPUT", "FORWARD"}, []string{"INPUT", "OUTPUT", "FORWARD"}, 160)
				})
				formRow("目标", func() {
					dlgSelect(newTarget, []string{"ACCEPT", "DROP", "REJECT"}, []string{"ACCEPT", "DROP", "REJECT"}, 160)
				})
				formRow("协议", func() {
					dlgSelect(newProtocol, []string{"tcp", "udp", "icmp", "all"}, []string{"tcp", "udp", "icmp", "all"}, 160)
				})
				formRow("来源", func() { ui.TextInput(newSource).Placeholder("0.0.0.0/0").Style(inputSt) })
				formRow("端口", func() { ui.TextInput(newPort).Placeholder("如 80 或 8000:9000").Style(inputSt) })
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Justify(s.End), s.Background(colSidebar),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
				dlgDefaultButton("取消", func() { addOpen.Set(false) })
				dlgPrimaryButton("添加", func() {
					go func() {
						err := app.Client.Post("/api/ssh/iptables-add", map[string]any{
							"session_id": sessionID, "table": newTable.Peek(), "chain": newChain.Peek(),
							"target": newTarget.Peek(), "protocol": newProtocol.Peek(),
							"source": newSource.Peek(), "port": newPort.Peek(),
						}, nil)
						app.postError(err)
						if err == nil {
							app.schedule(func() {
								addOpen.Set(false)
								toast("已添加")
								load()
							})
						}
					}()
				})
			})
		})
	}, func() {
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// diskNode 磁盘树节点。
type diskNode struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Name       string     `json:"name"`
	Path       string     `json:"path"`
	Size       string     `json:"size"`
	MountPoint string     `json:"mount_point"`
	FS         string     `json:"fs_type"`
	VGName     string     `json:"vg_name"`
	Children   []diskNode `json:"children"`
	Level      int        `json:"-"`
}

// diskManageDialog 复刻 DiskManageDialog：88% 宽、树表格（名称/路径/大小/挂载点/LVM 信息）。
func diskManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	rows := ui.NewSignalFunc([]diskNode{}, nil)
	loading := ui.NewSignal(true)
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool       `json:"success"`
				Tree    []diskNode `json:"tree"`
			}
			err := app.Client.Get(withQuery("/api/ssh/disk-partition/tree", map[string]string{"session_id": sessionID}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					var flat []diskNode
					var walk func(nodes []diskNode, level int)
					walk = func(nodes []diskNode, level int) {
						for _, n := range nodes {
							n.Level = level
							flat = append(flat, n)
							walk(n.Children, level+1)
						}
					}
					walk(resp.Tree, 0)
					rows.Set(flat)
				}
			})
		}()
	}
	toolDialogShell(panel, t, "磁盘管理", pctW(88), 80, func() {
		openLoad(load)
		dlgTableWrap(func() {
			cols := []ui.TableColumn{
				{Title: "名称", Width: 0, MinWidth: 320},
				{Title: "路径", Width: 0, MinWidth: 180},
				{Title: "大小", Width: 100},
				{Title: "挂载点", Width: 0, MinWidth: 180},
				{Title: "LVM信息", Width: 0, MinWidth: 140},
			}
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				list := rows.Get()
				if len(list) == 0 {
					dlgEmpty("暂无磁盘信息")
					return
				}
				ui.Table(list, func(v diskNode) string { return v.ID }, cols, func(v diskNode, col int) {
					switch col {
					case 0:
						ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Padding(0, 0, 0, float32(v.Level)*20))).Children(func() {
							ic := "coin"
							fg := colWarningText
							switch v.Kind {
							case "partition":
								ic, fg = "grid", colPurpleText
							case "pv":
								ic, fg = "box", colInfoText
							case "vg":
								ic, fg = "layers", colPurpleText
							case "lv":
								ic, fg = "document", colAccentHover
							case "filesystem":
								ic, fg = "folder", colAccent
							}
							icon(ic, 15, fg)
							ui.Text(v.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText)))
							dlgTag(diskKindLabel(v.Kind), colTextMuted, colMuted)
						})
					case 1:
						ui.Text(v.Path).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true)))
					case 2:
						ui.Text(v.Size).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 3:
						ui.Text(v.MountPoint).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true)))
					case 4:
						lvm := "-"
						switch v.Kind {
						case "pv":
							if v.VGName != "" {
								lvm = "→ " + v.VGName
							}
						case "vg":
							lvm = v.Name
						case "lv":
							if v.VGName != "" {
								lvm = v.VGName + " / " + v.Name
							} else {
								lvm = v.Name
							}
						}
						ui.Text(lvm).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
					}
				}).Label("磁盘管理")
			})
		})
	}, func() {
		dlgDefaultButton("刷新", func() { load() })
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

func diskKindLabel(kind string) string {
	switch kind {
	case "disk":
		return "磁盘"
	case "partition":
		return "分区"
	case "pv":
		return "物理卷"
	case "vg":
		return "卷组"
	case "lv":
		return "逻辑卷"
	case "filesystem":
		return "文件系统"
	}
	return kind
}

// userInfo 用户信息。
type userInfo struct {
	Name     string   `json:"name"`
	UID      int      `json:"uid"`
	GID      int      `json:"gid"`
	Home     string   `json:"home"`
	Shell    string   `json:"shell"`
	Status   string   `json:"status"`
	IsSystem bool     `json:"is_system"`
	IsSudo   bool     `json:"is_sudo"`
	Groups   []string `json:"groups"`
}

// groupInfo 用户组信息。
type groupInfo struct {
	Name    string   `json:"name"`
	GID     int      `json:"gid"`
	Members []string `json:"members"`
}

// userManageDialog 复刻 UserManageDialog：88% 宽、用户/用户组分段。
func userManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	tab := ui.NewSignal(0)
	userQ, groupQ, normal := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(false)
	users := ui.NewSignalFunc([]userInfo{}, nil)
	groups := ui.NewSignalFunc([]groupInfo{}, nil)
	loading := ui.NewSignal(true)
	load := func() {
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool        `json:"success"`
				Users   []userInfo  `json:"users"`
				Groups  []groupInfo `json:"groups"`
			}
			err := app.Client.Post("/api/ssh/users/list", map[string]any{"session_id": sessionID}, &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					users.Set(resp.Users)
					groups.Set(resp.Groups)
				}
			})
		}()
	}
	act := func(path string, body map[string]any) {
		body["session_id"] = sessionID
		go func() {
			err := app.Client.Post(path, body, nil)
			app.postError(err)
			if err == nil {
				app.schedule(func() {
					toast("操作成功")
					load()
				})
			}
		}()
	}
	dialogFrameSwitchTool(panel, "用户管理", pctW(88), 88, tab, []string{"用户", "用户组"}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
				ui.Dynamic(func() {
					if tab.Get() == 0 {
						dlgSearchInput(userQ, "搜索用户名、UID、Shell、所属组...", 0)
						ui.Checkbox(normal, "仅普通用户")
					} else {
						dlgSearchInput(groupQ, "搜索组名、GID、成员...", 0)
					}
				})
				dlgDefaultButton("刷新", func() { load() })
				ui.Dynamic(func() {
					if tab.Get() == 0 {
						dlgSuccessButton("+ 添加用户", func() { userForm("添加用户", "", act) })
					} else {
						dlgSuccessButton("+ 添加用户组", func() { userForm("添加用户组", "", act) })
					}
				})
			})
			ui.DynamicOn(tab.Get, func(idx int) {
				if idx == 0 {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
						ui.Dynamic(func() {
							if loading.Get() {
								dlgEmpty("加载中…")
								return
							}
							list := []userInfo{}
							q := strings.ToLower(strings.TrimSpace(userQ.Get()))
							for _, v := range users.Get() {
								if normal.Get() && v.IsSystem {
									continue
								}
								if strings.Contains(strings.ToLower(v.Name+" "+strconv.Itoa(v.UID)+" "+v.Shell+" "+strings.Join(v.Groups, " ")), q) {
									list = append(list, v)
								}
							}
							if len(list) == 0 {
								dlgEmpty("暂无用户")
								return
							}
							cols := []ui.TableColumn{
								{Title: "用户名", Width: 130},
								{Title: "UID / GID", Width: 120},
								{Title: "主目录", Width: 0, MinWidth: 150},
								{Title: "登录 Shell", Width: 0, MinWidth: 150},
								{Title: "所属组", Width: 0, MinWidth: 150},
								{Title: "状态", Width: 90},
								{Title: "操作", Width: 240},
							}
							ui.Table(list, func(v userInfo) string { return v.Name }, cols, func(v userInfo, col int) {
								switch col {
								case 0:
									ui.Row().Style(s.Gap(4)).Children(func() {
										ui.Text(v.Name).Style(labelSt)
										if v.IsSudo {
											dlgTag("sudo", colWarningText, colWarningSoft)
										}
									})
								case 1:
									ui.Textf("%d / %d", v.UID, v.GID).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
								case 2:
									ui.Text(v.Home).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.SingleLine(true)))
								case 3:
									ui.Text(v.Shell).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.SingleLine(true)))
								case 4:
									ui.Text(strings.Join(v.Groups, ", ")).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true)))
								case 5:
									fg, bg, label := colTextMuted, colMuted, "未知"
									switch v.Status {
									case "active":
										fg, bg, label = colAccentHover, colAccentSoft, "正常"
									case "locked":
										fg, bg, label = colDangerText, colDangerSoft, "锁定"
									case "no_password":
										fg, bg, label = colWarningText, colWarningSoft, "无密码"
									}
									dlgTag(label, fg, bg)
								case 6:
									ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center))).Children(func() {
										toolLink("改密", colAccentHover, func() { userForm("修改密码", v.Name, act) })
										toolLink("Shell", colInfoText, func() { editAccount(v, "登录 Shell", act) })
										toolLink("组", colInfoText, func() { editAccount(v, "所属组", act) })
										label, op := "锁定", "lock"
										if v.Status == "locked" {
											label, op = "解锁", "unlock"
										}
										toolLink(label, colWarningText, func() {
											confirmDialog(ui.NewSignal(true), label+"用户", label+" "+v.Name+"？", "确定", func() { act("/api/ssh/users/update", map[string]any{"username": v.Name, "action": op}) })
										})
										toolLink("删除", colDangerText, func() { editAccount(v, "删除用户", act) })
									})
								}
							}).Label("用户列表")
						})
					})
				} else {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
						ui.Dynamic(func() {
							if loading.Get() {
								dlgEmpty("加载中…")
								return
							}
							list := []groupInfo{}
							q := strings.ToLower(strings.TrimSpace(groupQ.Get()))
							for _, v := range groups.Get() {
								if strings.Contains(strings.ToLower(v.Name+" "+strconv.Itoa(v.GID)+" "+strings.Join(v.Members, " ")), q) {
									list = append(list, v)
								}
							}
							if len(list) == 0 {
								dlgEmpty("暂无用户组")
								return
							}
							cols := []ui.TableColumn{
								{Title: "组名", Width: 160},
								{Title: "GID", Width: 100},
								{Title: "成员", Width: 0, MinWidth: 260},
								{Title: "操作", Width: 100},
							}
							ui.Table(list, func(v groupInfo) string { return v.Name }, cols, func(v groupInfo, col int) {
								switch col {
								case 0:
									ui.Text(v.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText)))
								case 1:
									ui.Text(strconv.Itoa(v.GID)).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
								case 2:
									ui.Text(strings.Join(v.Members, ", ")).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true)))
								case 3:
									coloredToolButton("删除", colDangerText, colSurface, colSurface, func() {
										ask := ui.NewSignal(true)
										confirmDialog(ask, "确认删除", "确定删除用户组 "+v.Name+" 吗？", "删除", func() {
											act("/api/ssh/users/group-delete", map[string]any{"name": v.Name})
										})
									})
								}
							}).Label("用户组列表")
						})
					})
				}
			})
		})
	}, func() {
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
	openLoad(load)
}

// shellJob 后台作业。
type shellJob struct {
	Kind    string `json:"kind"`
	JobNum  int    `json:"job_num"`
	PID     int    `json:"pid"`
	State   string `json:"state"`
	Command string `json:"command"`
}

// shellJobManageDialog 复刻 ShellJobManageDialog：85% 宽、表格 + fg/bg 操作。
func shellJobManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]shellJob{}, nil)
	loading := ui.NewSignal(true)
	busy, suspended := ui.NewSignal(false), ui.NewSignal(false)
	first := true
	load := func() {
		auto := "0"
		if first {
			auto = "1"
			first = false
		}
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool `json:"success"`
				Data    struct {
					Busy      bool       `json:"terminal_busy"`
					Suspended bool       `json:"auto_suspended"`
					Jobs      []shellJob `json:"jobs"`
				} `json:"data"`
			}
			err := app.Client.Get(withQuery("/api/ssh/shell-jobs", map[string]string{
				"session_id": sessionID, "auto_suspend": auto,
			}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err == nil && resp.Success {
					items.Set(resp.Data.Jobs)
					busy.Set(resp.Data.Busy)
					suspended.Set(resp.Data.Suspended)
				}
			})
		}()
	}
	act := func(action string, jobNum int) {
		go func() {
			err := app.Client.Post("/api/ssh/shell-jobs/action", map[string]any{
				"session_id": sessionID, "action": action, "job_num": jobNum,
			}, nil)
			app.postError(err)
			if err == nil {
				app.schedule(func() {
					toast("操作已发送")
					ui.Current().After(600*time.Millisecond, func() {
						if t.SessionID == sessionID && t.dialogOpen.Peek() == "shell-job-manage" {
							load()
						}
					})
				})
			}
		}()
	}
	toolDialogShell(panel, t, "任务管理", pctW(85), 80, func() {
		openLoad(load)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
			ui.Dynamic(func() {
				if busy.Get() {
					dlgTag("终端忙碌", colWarningText, colWarningSoft)
				} else if suspended.Get() {
					dlgTag("已暂停前台任务", colInfoText, colInfoSoft)
				} else {
					ui.Text("Shell 作业（jobs）").Style(subtleSt)
				}
				if n := len(items.Get()); n > 0 {
					ui.Textf("%d 个任务", n).Style(subtleSt)
				}
			})
			ui.Spacer()
			dlgDefaultButton("刷新", func() { load() })
		})
		dlgTableWrap(func() {
			cols := []ui.TableColumn{
				{Title: "类型", Width: 80},
				{Title: "#", Width: 56},
				{Title: "PID", Width: 90},
				{Title: "状态", Width: 140},
				{Title: "命令", Width: 0, MinWidth: 260},
				{Title: "操作", Width: 160, Align: s.Center},
			}
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("加载中…")
					return
				}
				list := items.Get()
				if len(list) == 0 {
					dlgEmpty("暂无后台任务")
					return
				}
				ui.Table(list, func(v shellJob) string { return v.Kind + "|" + strconv.Itoa(v.JobNum) + "|" + strconv.Itoa(v.PID) }, cols, func(v shellJob, col int) {
					switch col {
					case 0:
						fg, bg := colInfoText, colInfoSoft
						label := "前台"
						switch v.Kind {
						case "suspended":
							fg, bg, label = colWarningText, colWarningSoft, "挂起"
						case "background":
							fg, bg, label = colPurpleText, colPurpleSoft, "后台"
						}
						dlgTag(label, fg, bg)
					case 1:
						ui.Text(strconv.Itoa(v.JobNum)).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 2:
						ui.Text(strconv.Itoa(v.PID)).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 3:
						ui.Text(v.State).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true)))
					case 4:
						ui.Text(v.Command).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.SingleLine(true)))
					case 5:
						ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							if v.Kind == "foreground" {
								toolLink("转后台", colWarningText, func() { act("to_background", v.JobNum) })
								return
							}
							if v.JobNum > 0 {
								toolLink("转前台", colInfoText, func() { act("fg", v.JobNum) })
								if v.Kind == "suspended" {
									toolLink("转后台", colAccentHover, func() { act("bg", v.JobNum) })
								}
							}
						})
					}
				}).Label("后台任务")
			})
		})
	}, func() {
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// logAnalysisDialog 复刻 LogAnalysisDialog：80% 宽、文件路径 + 行数 + 分析按钮 + 结果表格。
func logAnalysisDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	path := ui.NewSignal("")
	lines := ui.NewSignal("2000")
	loading := ui.NewSignal(false)
	items := ui.NewSignalFunc([]map[string]string{}, nil)
	run := func() {
		if strings.TrimSpace(path.Peek()) == "" {
			toast("请输入日志文件路径")
			return
		}
		lineCount, err := strconv.Atoi(lines.Peek())
		if err != nil || lineCount < 1 {
			toast("请输入有效行数")
			return
		}
		file, sid := path.Peek(), sessionID
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success bool `json:"success"`
				Data    struct {
					Items []map[string]any `json:"items"`
				} `json:"data"`
			}
			err := app.Client.Post("/api/ssh/log/analyze", map[string]any{
				"session_id": sid, "path": file, "lines": lineCount,
			}, &resp)
			app.schedule(func() {
				loading.Set(false)
				if err != nil {
					toast(err.Error())
					return
				}
				items.Set(appuiTable(resp.Data.Items, []string{"level", "message", "count"}))
			})
		}()
	}
	toolDialogShell(panel, t, "项目日志", pctW(80), 88, func() {
		logBrowser(app, sessionID, path)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {

			ui.Text("最新行数").Style(subtleSt)
			ui.TextInput(lines).Placeholder("行数").Style(s.Width(120))
			dlgPrimaryButton("分析", func() { run() })
		})
		dlgTableWrap(func() {
			cols := []ui.TableColumn{
				{Title: "级别", Width: 90},
				{Title: "错误/警告信息", Width: 0, MinWidth: 520},
				{Title: "出现次数", Width: 110, Align: s.End},
			}
			ui.Dynamic(func() {
				if loading.Get() {
					dlgEmpty("分析中…")
					return
				}
				list := items.Get()
				if len(list) == 0 {
					dlgEmpty("暂无分析结果")
					return
				}
				ui.Table(list, func(m map[string]string) string { return m["__key"] }, cols, func(m map[string]string, col int) {
					switch col {
					case 0:
						fg, bg := colInfoText, colInfoSoft
						if m["level"] == "ERROR" {
							fg, bg = colDangerText, colDangerSoft
						} else if m["level"] == "WARN" {
							fg, bg = colWarningText, colWarningSoft
						}
						dlgTag(m["level"], fg, bg)
					case 1:
						ui.Text(m["message"]).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true)))
					case 2:
						ui.Text(m["count"]).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					}
				}).Label("日志分析")
			})
		})
	}, func() {
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}

// nginxManageDialog 复刻 NginxManageDialog：88% 宽、证书管理/服务管理 分段。
func nginxManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	tab := ui.NewSignal(0)
	root := ui.NewSignal("/etc/nginx/conf.d")
	search := ui.NewSignal("")
	var seq int

	certs := ui.NewSignalFunc([]map[string]any{}, nil)
	servers := ui.NewSignalFunc([]map[string]any{}, nil)
	loading := ui.NewSignal(true)
	load := func() {
		idx := tab.Peek()
		seq++
		request := seq
		q := map[string]string{"session_id": sessionID, "root": root.Peek()}
		app.schedule(func() { loading.Set(true) })
		go func() {
			var resp struct {
				Success   bool             `json:"success"`
				Root      string           `json:"root"`
				Certs     []map[string]any `json:"certs"`
				Unsecured []string         `json:"no_cert_configs"`
				Servers   []map[string]any `json:"servers"`
			}

			var err error
			if idx == 0 {
				err = app.Client.Get(withQuery("/api/ssh/nginx-certs", q), &resp)
			} else {
				err = app.Client.Get(withQuery("/api/ssh/nginx-servers", q), &resp)
			}
			app.schedule(func() {
				if request != seq || tab.Peek() != idx {
					return
				}
				loading.Set(false)
				if err != nil {
					toastError(err)
					return
				}
				if resp.Root != "" {
					root.Set(resp.Root)
				}
				if len(resp.Unsecured) > 0 {
					resp.Certs = append(resp.Certs, map[string]any{"name": "未配置证书", "configs": resp.Unsecured})
				}
				certs.Set(resp.Certs)
				servers.Set(resp.Servers)
			})
		}()
	}
	ui.Watch(tab.Get, func(int, int) { load() })
	dialogFrameSwitchTool(panel, "Nginx 管理", pctW(88), 88, tab, []string{"证书管理", "服务管理"}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
				ui.Text("配置目录").Style(labelSt)
				ui.TextInput(root).OnSubmit(func() { load() }).Style(s.Of(s.Width(260)))
				dlgDefaultButton("刷新", func() { load() })
				dlgDefaultButton("检查配置", func() {
					go func() {
						var resp map[string]any
						err := app.Client.Post("/api/ssh/nginx-certs/test", map[string]any{"session_id": sessionID}, &resp)
						app.postError(err)
						if err == nil {
							app.schedule(func() { toast(MapString(resp, "message") + " " + MapString(resp, "output")) })
						}
					}()
				})
				dlgPrimaryButton("重启 Nginx", func() {
					confirmDialog(ui.NewSignal(true), "重启 Nginx", "将先执行配置检测，通过后重启 Nginx。是否继续？", "重启", func() {
						go func() {
							err := app.Client.Post("/api/ssh/nginx-certs/restart", map[string]any{"session_id": sessionID}, nil)
							app.postError(err)
							if err == nil {
								app.schedule(func() { toast("Nginx 已重启") })
							}
						}()
					})
				})
			})
			ui.DynamicOn(tab.Get, func(idx int) {
				if idx == 1 {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
						ui.TextInput(search).Placeholder("搜索域名、端口、路径、反代地址...").Style(s.Grow(1))
						dlgDefaultButton("导出", func() { app.exportNginx(nginxRows(servers.Peek(), search.Peek())) })
					})
				}
				ui.Dynamic(func() {
					if loading.Get() {
						dlgEmpty("加载中…")
						return
					}
					if idx == 0 {
						nginxConfigs(app, t.SessionID, root.Get(), certs.Get(), load)
					} else {
						list := nginxRows(servers.Get(), search.Get())
						if len(list) == 0 {
							dlgEmpty("暂无站点配置")
							return
						}
						ui.Table(list, rowKey, []ui.TableColumn{
							{Title: "类型", Width: 88}, {Title: "域名 / 监听", Width: 0, MinWidth: 200},
							{Title: "本地路径 / 反代地址", Width: 0, MinWidth: 240}, {Title: "配置文件", Width: 0, MinWidth: 180},
						}, func(m map[string]string, col int) {
							switch col {
							case 0:
								dlgTag(m["type"], colInfoText, colInfoSoft)
							case 1:
								ui.Text(m["server_names"] + "  " + m["listen"]).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.SingleLine(true)))
							case 2:
								ui.Text(m["root"] + "  " + m["proxy_target"]).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true)))
							case 3:
								ui.Text(m["config_file"]).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true)))
							}
						}).Label("站点列表")
					}
				})
			})
		})
	}, func() {
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
	openLoad(load)
}

// openLoad 在窗口主线程上执行初始加载（避免在视图构建期间写信号）。
func openLoad(load func()) {
	if c := ui.Current(); c != nil {
		c.Post(load)
	}
}

// dialogFrameSwitchTool 工具对话框的分段头部外壳：open 由 t.dialogOpen 等于 id 驱动。
func dialogFrameSwitchTool(panel ui.Element, title string, width dlgWidth, height float32,
	tabs *ui.Signal[int], labels []string, body func(), footer func()) {

	panel.Style(s.Of(width.attr(), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12),
		s.Overflow(s.Clip), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
	if height > 0 {
		panel.Style(s.Of(width.attr(), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12),
			s.Overflow(s.Clip), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG}), s.Height(s.Percent(height))))
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
		s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 28, 0, 0))).Children(func() {
			ui.Box().Style(s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Align(s.Center))).
				Children(func() {
					ui.Text(title).Style(s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText), s.NoWrap(true)))
				})
			segmentedTabs(tabs, labels)
		})
	})
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16, 20), s.Gap(12))).Children(body)
	if footer != nil {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Align(s.Center), s.Justify(s.End),
			s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(footer)
	}
}
