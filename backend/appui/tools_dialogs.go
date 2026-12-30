package appui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toolDialogShell 工具对话框通用外壳：操作跟随内容。
func toolDialogShell(panel ui.Element, title string, body func(), actions func()) {
	toolWorkspace(panel, title, nil, nil, body, actions)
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
	case "disk-manage":
		diskViewDialog(app, t, panel)
	case "disk-partition":
		partitionDialog(app, t, panel)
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

	panel.Style(toolDialogPanelStyle())
	ui.Row().Style(dialogHeaderSt).Children(func() {
		ui.Text(spec.Title).Style(titleSt)
	})
	ui.Column().Style(s.Of(dialogBodySt, s.Padding(16, 20), s.Gap(12))).Children(func() {
		toolDialogBody(app, t, spec)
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
	hostDialog(panel, "system-info", 620, loading, load, func() {
		if !info.Get() {
			ui.Text("暂无系统信息，请刷新重试").Style(subtleSt)
			return
		}
		systemSummary(data.Get())
	})
	openLoad(load)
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
	toolDialogShell(panel, toolByID("port-query").Title, func() {
		openLoad(load)
		dlgToolbar(func() {
			dlgSelect(proto, []string{"all", "TCP", "UDP"}, []string{"全部", "TCP", "UDP"}, 120)
			dlgSearchInput(keyword, "搜索端口、协议、地址、状态或进程", 0)
			dlgDefaultButton("刷新", load)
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
						toolCell(v.LocalAddr)
					case 3:
						toolCell(v.Process)
					case 4:
						pid := "-"
						if v.PID > 0 {
							pid = strconv.Itoa(v.PID)
						}
						ui.Text(pid).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 5:
						ui.Text(v.State).Style(s.Of(s.FontSize(12), s.TextColor(portStateColor(v.State))))
					}
				}).RowHeight(40).Label("端口列表")
			})
		})
	}, nil)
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
	toolDialogShell(panel, toolByID("process-manage").Title, func() {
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
				{Title: "命令", Width: 0, MinWidth: 138},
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
						toolCell(v.Name)
					case 3:
						ui.Text(strconv.FormatFloat(v.CPUPercent, 'f', 2, 64) + "%").Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 4:
						ui.Text(formatSize(int64(v.MemoryMB * 1024 * 1024))).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 5:
						ui.Text(v.State).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
					case 6:
						ui.Text(v.Command).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true))).Tooltip(v.Command)
					case 7:
						ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							listButton("结束", btnDanger, func() {
								killProc(app, t, v.PID, "TERM")
							})
							listButton("强杀", btnDanger, func() {
								killProc(app, t, v.PID, "KILL")
							})
						})
					}
				}).RowHeight(40).Label("进程列表")
			})
		})
	}, nil)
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
	label := "结束"
	if signal == "KILL" {
		label = "强杀"
	}
	confirmDialog(ask, label, "确定"+label+"进程 "+strconv.Itoa(pid)+" 吗？", "确定", func() {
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

func ipListDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]ipItem{}, nil)
	loading := ui.NewSignal(true)
	loadError := ui.NewSignal("")
	load := func() {
		loading.Set(true)
		loadError.Set("")
		go func() {
			var resp struct {
				Success bool     `json:"success"`
				Data    []ipItem `json:"data"`
			}
			err := app.Client.Get(withQuery("/api/ssh/ip-list", map[string]string{"session_id": sessionID}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err != nil {
					loadError.Set(err.Error())
					return
				}
				if !resp.Success {
					loadError.Set("无法读取 IP 地址，请重试")
					return
				}
				items.Set(resp.Data)
			})
		}()
	}
	toolDialogShell(panel, toolByID("ip-list").Title, func() {
		openLoad(load)
		ipAddressView(items, loading, loadError, load)
	}, nil)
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
	toolDialogShell(panel, toolByID("dir-usage").Title, func() {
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
			dlgPrimaryButton("分析", load)
			dlgDefaultButton("刷新", load)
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
							listButton("复制", btnInfo, func() {
								if c := ui.Current(); c != nil {
									c.WriteClipboard(v.Path)
								}
								app.schedule(func() { toast("路径已复制") })
							})
							if v.Kind != "file" {
								listButton("进入", btnInfo, func() {
									pathInput.Set(v.Path)
									load()
								})
							}
						})
					}
				}).Label("目录占用")
			})
		})
	}, nil)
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

func commandHistoryDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]commandHistoryItem{}, nil)
	loading := ui.NewSignal(true)
	loadError := ui.NewSignal("")
	load := func() {
		loading.Set(true)
		loadError.Set("")
		go func() {
			var resp struct {
				Success bool                 `json:"success"`
				Items   []commandHistoryItem `json:"items"`
			}
			err := app.Client.Get(withQuery("/api/ssh/command-history", map[string]string{"session_id": sessionID}), &resp)
			app.schedule(func() {
				loading.Set(false)
				if err != nil {
					loadError.Set(err.Error())
					return
				}
				if !resp.Success {
					loadError.Set("无法读取历史命令，请重试")
					return
				}
				items.Set(resp.Items)
			})
		}()
	}
	toolDialogShell(panel, toolByID("command-history").Title, func() {
		openLoad(load)
		commandHistoryView(items, loading, loadError, load, func(cmd string) { t.runCommand(cmd); t.dialogOpen.Set("") })
	}, nil)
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
	toolDialogShell(panel, toolByID("journal-log").Title, func() {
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
			dlgPrimaryButton("加载", load)
			dlgDefaultButton("复制", func() {
				if c := ui.Current(); c != nil && logText.Peek() != "" {
					c.WriteClipboard(logText.Peek())
					app.schedule(func() { toast("已复制") })
				}
			})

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
	}, nil)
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
	dialogFrameSwitchTool(panel, toolByID("network-diag").Title, tab, labels, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
			ui.DynamicOn(tab.Get, func(idx int) {
				dlgToolbar(func() {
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
					dlgDefaultButton("复制结果", func() { ui.Current().WriteClipboard(output.Peek()); toast("已复制") }).Disabled(func() bool { return output.Get() == "" })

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
	}, nil)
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

func timeSyncDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	info := ui.NewSignalFunc(timeSyncInfo{}, nil)
	available := ui.NewSignal(false)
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
				available.Set(err == nil && resp.Success)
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
	hostDialog(panel, "time-sync", 720, loading, load, func() {
		if !available.Get() {
			ui.Text("无法读取服务器时间，请刷新重试").Style(subtleSt)
			return
		}
		timeSettings(info.Get(), tz, ntpServer, act)
	})
	openLoad(load)
}

func timeSettings(d timeSyncInfo, tz, ntpServer *ui.Signal[string], act func(string, map[string]any, string)) {
	viewport := ui.Current().Size()
	card := s.Of(s.Width(s.Fill), s.Padding(14), s.Gap(10), s.Radius(10), s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSurface), s.Shrink(0), s.Dynamic(func() s.Attr {
		if viewport.Get().Height < 680 {
			return s.Of(s.Padding(7, 12), s.Gap(6))
		}
		return s.Attr{}
	}))
	heading := s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText))
	row := s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))
	ui.Column().Style(card).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text("远程本地时间").Style(heading)
			ui.Spacer()
			dlgTag(fmt.Sprintf("时钟偏差 %+d 秒", d.Offset), colInfoText, colInfoSoft)
		})
		ui.Text(d.LocalTime).Style(monoSt, s.FontSize(19), s.FontWeight(s.Semibold), s.TextColor(colText), s.Width(s.Fill), s.SingleLine(true)).Tooltip(d.LocalTime)
		hostValue("UTC 时间", d.UTCTime)
		hostValue("RTC 使用本地时区", timeFlag(d.RTC, "是", "否"))
		ui.Row().Style(row).Children(func() {
			listButton("timedatectl", btnDefault, func() { toolResult("timedatectl", d.Raw+"\n"+d.Tracking) })
			ui.Spacer()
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
	ui.Column().Style(card).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text("系统时区").Style(heading)
			ui.Text(d.Timezone).Style(subtleSt, s.MinWidth(0), s.SingleLine(true)).Tooltip(d.Timezone)
		})
		ui.Row().Style(row).Children(func() {
			ui.TextInput(tz).Placeholder("如 Asia/Shanghai").Style(s.Grow(1), s.MinWidth(0), s.Height(32))
			dlgDefaultButton("保存时区", func() { act("/api/ssh/time/set-timezone", map[string]any{"timezone": tz.Peek()}, "时区已更新") })
		})
	})
	ui.Column().Style(card).Children(func() {
		ui.Row().Style(row).Children(func() {
			ui.Text("NTP 自动校时").Style(heading)
			fg, bg := colTextMuted, colMuted
			if d.NTPEnabled == "yes" {
				fg, bg = drawerGreen, colAccentSoft
			}
			dlgTag(timeFlag(d.NTPEnabled, "已启用", "未启用"), fg, bg)
			ui.Spacer()
			listButton("启用", btnDefault, func() { act("/api/ssh/time/set-ntp", map[string]any{"enabled": true}, "已启用 NTP") })
			listButton("停用", btnDefault, func() { act("/api/ssh/time/set-ntp", map[string]any{"enabled": false}, "已停用 NTP") })
		})
		hostValue("时间服务", d.NTPService+" · "+timeFlag(d.NTPSynced, "已同步", "未同步"))
		hostValue("当前时间源", d.NTPServers)
		ui.Row().Style(row).Children(func() {
			ui.TextInput(ntpServer).Placeholder("NTP 服务器").Style(s.Grow(1), s.MinWidth(0), s.Height(32))
			dlgPrimaryButton("一键部署 / 启用", func() { act("/api/ssh/time/setup-ntp", map[string]any{"server": ntpServer.Peek()}, "NTP 配置成功") })
		})
	})
}

func timeFlag(raw, yes, no string) string {
	switch raw {
	case "yes":
		return yes
	case "no":
		return no
	case "", "unknown":
		return "未知"
	default:
		return raw
	}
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
	toolDialogShell(panel, toolByID("crontab").Title, func() {
		openLoad(load)
		dlgToolbar(func() {
			dlgSearchInput(keyword, "搜索定时任务", 0)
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
							ui.Text(v.Command).Style(s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.TextColor(colText), s.SingleLine(true))).Tooltip(v.Command)
							copyChip(app, v.Command)
						})
					case 2:
						ui.Text(v.User).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
					case 3:
						ui.Row().Style(s.Of(s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							listButton("删除", btnDanger, func() {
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
				}).RowHeight(40).Label("定时任务")
			})
		})
		dialogWithClose(addOpen, func(panel ui.Element) {
			panel.Style(compactPanelStyle(520))
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 20), s.Background(colSidebar),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Align(s.Center))).Children(func() {
				ui.Text("添加任务").Style(titleSt)
			})
			ui.Column().Style(s.Of(dialogBodySt, s.Gap(14))).Children(func() {
				formRow("Cron 表达式", func() {
					ui.TextInput(newSchedule).Placeholder("*/5 * * * *").Style(inputSt)
				})
				formRow("执行命令", func() {
					ui.TextInput(newCommand).Placeholder("命令内容").Style(inputSt)
				})
			})
			formFooter(func() {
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
	}, nil)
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
	dialogFrameSwitchTool(panel, toolByID("user-manage").Title, tab, []string{"用户", "用户组"}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
			dlgToolbar(func() {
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
								{Title: "用户名", Width: 104},
								{Title: "UID / GID", Width: 102},
								{Title: "主目录", MinWidth: 94},
								{Title: "登录 Shell", MinWidth: 96},
								{Title: "所属组", MinWidth: 86},
								{Title: "状态", Width: 90},
								{Title: "操作", Width: 156},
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
									toolCell(v.Home)
								case 3:
									toolCell(v.Shell)
								case 4:
									toolCell(strings.Join(v.Groups, ", "))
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
										listButton("改密", btnSuccess, func() { userForm("修改密码", v.Name, act) })
										actionMenu("更多", btnList, func(m *ui.Menu) {
											m.Item("登录 Shell").OnClick(func() { editAccount(v, "登录 Shell", act) })
											m.Item("所属组").OnClick(func() { editAccount(v, "所属组", act) })
											label, op := "锁定", "lock"
											if v.Status == "locked" {
												label, op = "解锁", "unlock"
											}
											m.Item(label).OnClick(func() {
												confirmDialog(ui.NewSignal(true), label, label+" "+v.Name+"？", "确定", func() { act("/api/ssh/users/update", map[string]any{"username": v.Name, "action": op}) })
											})
											m.Separator()
											m.Item("删除用户").Danger().OnClick(func() { editAccount(v, "删除用户", act) })
										})
									})
								}
							}).RowHeight(40).Label("用户列表")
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
									listButton("删除", btnDanger, func() {
										ask := ui.NewSignal(true)
										confirmDialog(ask, "删除", "确定删除用户组 "+v.Name+" 吗？", "删除", func() {
											act("/api/ssh/users/group-delete", map[string]any{"name": v.Name})
										})
									})
								}
							}).RowHeight(40).Label("用户组列表")
						})
					})
				}
			})
		})
	}, nil)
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

func shellJobManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	items := ui.NewSignalFunc([]shellJob{}, nil)
	loading := ui.NewSignal(true)
	loadError := ui.NewSignal("")
	busy, suspended := ui.NewSignal(false), ui.NewSignal(false)
	first := true
	load := func() {
		auto := "0"
		if first {
			auto = "1"
			first = false
		}
		loading.Set(true)
		loadError.Set("")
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
				if err != nil {
					loadError.Set(err.Error())
					return
				}
				if !resp.Success {
					loadError.Set("无法读取任务，请重试")
					return
				}
				items.Set(resp.Data.Jobs)
				busy.Set(resp.Data.Busy)
				suspended.Set(resp.Data.Suspended)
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
	toolDialogShell(panel, toolByID("shell-job-manage").Title, func() {
		openLoad(load)
		shellJobsView(items, loading, loadError, busy, suspended, load, act)
	}, nil)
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
	dialogFrameSwitchTool(panel, toolByID("nginx-manage").Title, tab, []string{"证书管理", "服务管理"}, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
			dlgToolbar(func() {
				ui.Text("配置目录").Style(labelSt)
				ui.TextInput(root).OnSubmit(load).Style(s.Grow(1), s.MinWidth(0), s.Height(32))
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
						}).RowHeight(40).Label("站点列表")
					}
				})
			})
		})
	}, nil)
	openLoad(load)
}

// openLoad 在窗口主线程上执行初始加载（避免在视图构建期间写信号）。
func openLoad(load func()) {
	if c := ui.Current(); c != nil {
		c.Post(load)
	}
}

// dialogFrameSwitchTool 工具对话框的分段头部外壳：open 由 t.dialogOpen 等于 id 驱动。
func dialogFrameSwitchTool(panel ui.Element, title string,
	tabs *ui.Signal[int], labels []string, body func(), actions func()) {
	toolWorkspace(panel, title, tabs, labels, body, actions)
}

func toolDialogPanelStyle() s.Attr {
	return s.Of(s.Width(s.Percent(96)), s.Height(s.Percent(92)), s.MaxWidth(s.Percent(96)),
		s.Padding(0), s.Gap(0), s.Radius(12),
		s.Overflow(s.Clip), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG}))
}
