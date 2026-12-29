package appui

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type quickCommandItem struct {
	ID        int64  `json:"id"`
	GroupID   int64  `json:"group_id"`
	Name      string `json:"name"`
	Command   string `json:"command"`
	SortOrder int    `json:"sort_order"`
}

type quickGroupItem struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (a *App) importConfigFile(localPath string) error {
	f, err := os.Open(localPath)
	if err != nil {
		return err
	}
	defer f.Close()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	w, err := mw.CreateFormFile("file", filepath.Base(localPath))
	if err != nil {
		return err
	}
	if _, err := io.Copy(w, f); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, "/api/import", &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	_, err = a.Client.DoRequest(req)
	return err
}

func registerFeatureDialogs(a *App) {
	importExportDialog(a)
	quickCommandDialog(a)
	serviceStatsDialog(a)
}

// registerLogsDialog 复刻 ConnectionLogs：82% 宽弹窗、工具栏（服务器筛选 + 共 N 条 + 清空日志）+ 表格。
func registerLogsDialog(a *App) {
	dialogFrame(a.LogsDialog, "连接日志", pctW(82), 90, func() {
		serverSel := ui.NewSignal("0")
		var generation int
		load := func() {
			generation++
			ticket, id := generation, serverSel.Peek()
			a.Logs.Set(nil)
			go func() {
				var list []LogItem
				err := a.Client.Get("/api/logs?server_id="+id, &list)
				a.schedule(func() {
					if generation != ticket || !a.LogsDialog.Peek() {
						return
					}
					if err != nil {
						toastError(err)
						return
					}
					a.Logs.Set(list)
				})
			}()
		}
		ui.Watch(serverSel.Get, func(string, string) { load() })
		openLoad(load)
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
			dlgToolbar(func() {
				ui.Dynamic(func() {
					values, labels := []string{"0"}, []string{"全部服务器"}
					for _, srv := range a.Servers.Get() {
						values = append(values, strconv.FormatInt(srv.ID, 10))
						labels = append(labels, srv.Name)
					}
					dlgSelect(serverSel, values, labels, 220)
				})
				ui.Spacer()
				ui.Textf("共 %d 条", ui.NewMemoFunc(func() int { return len(a.Logs.Get()) }, nil)).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
				dlgDangerButton("清空日志", func() {
					id := serverSel.Peek()
					ask := ui.NewSignal(true)
					confirmDialog(ask, "确认清空", "确定要清空连接日志吗？此操作不可恢复。", "确定", func() {
						go func() {
							err := a.Client.Delete("/api/logs?server_id="+id, nil)
							a.postError(err)
							if err == nil {
								a.schedule(func() { load(); toast("日志已清空") })
							}
						}()
					})
				})
			})
			dlgTableWrap(func() {
				cols := []ui.TableColumn{
					{Title: "时间", Width: 180},
					{Title: "服务器", Width: 0, MinWidth: 120},
					{Title: "地址", Width: 0, MinWidth: 140},
					{Title: "类型", Width: 88, Align: s.Center},
					{Title: "状态", Width: 88, Align: s.Center},
					{Title: "消息", Width: 0, MinWidth: 200},
				}
				ui.Dynamic(func() {
					if len(a.Logs.Get()) == 0 {
						dlgEmpty("暂无连接日志")
						return
					}
					ui.Table(a.Logs.Get(), func(l LogItem) int64 { return l.ID }, cols, func(l LogItem, col int) {
						switch col {
						case 0:
							ui.Text(l.ConnectedAt).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.NoWrap(true)))
						case 1:
							ui.Text(l.ServerName)
						case 2:
							ui.Text(l.Host)
						case 3:
							dlgTag(strings.ToUpper(l.Type), protoTagFG(l.Type), protoTagBG(l.Type))
						case 4:
							if l.Status == "success" {
								dlgTag("成功", colAccentHover, colAccentSoft)
							} else {
								dlgTag("失败", colDangerText, colDangerSoft)
							}
						case 5:
							ui.Text(l.Message).Style(s.SingleLine(true))
						}
					}).Label("连接日志")
				})
			})
		})
	}, nil)

}

func protoTagFG(proto string) s.Color { return colAccentHover }
func protoTagBG(proto string) s.Color { return colAccentSoft }

// registerStatusDialog 复刻 ServerStatus：90vw 弹窗、刷新/共 N 台/在线/离线 chips + 状态表格。
func registerStatusDialog(a *App) {
	filter := ui.NewSignal("all")
	dialogFrame(a.StatusDialog, "服务器状态监控", pctW(90), 90, func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
			dlgToolbar(func() {
				dlgPrimaryButton("刷新状态", func() { a.refreshStatus() })
				ui.Spacer()
				ui.Dynamic(func() {
					total, online, offline := a.statusCounts()
					chipBtn("共 "+strconv.Itoa(total)+" 台", filter, "all", colTextMuted, colSurface, colBorder)
					chipBtn("在线 "+strconv.Itoa(online), filter, "online", colAccentHover, colAccentSoft, colAccent)
					chipBtn("离线 "+strconv.Itoa(offline), filter, "offline", colDangerText, colDangerSoft, colDangerText)
				})
			})
			dlgTableWrap(func() {
				cols := []ui.TableColumn{
					{Title: "#", Width: 48},
					{Title: "分组", Width: 0, MinWidth: 160},
					{Title: "服务器名称", Width: 0, MinWidth: 180},
					{Title: "检测地址", Width: 180},
					{Title: "状态", Width: 120, Align: s.Center},
					{Title: "操作", Width: 100, Align: s.Center},
				}
				ui.Dynamic(func() {
					list := a.Statuses.Get()
					f := filter.Get()
					var shown []StatusItem
					for _, v := range list {
						if f == "online" && v.Status != "online" {
							continue
						}
						if f == "offline" && v.Status == "online" {
							continue
						}
						shown = append(shown, v)
					}
					if len(shown) == 0 {
						dlgEmpty("暂无服务器")
						return
					}
					ui.Table(shown, func(v StatusItem) int64 { return v.ID }, cols, func(v StatusItem, col int) {
						switch col {
						case 0:
							ui.Text(strconv.Itoa(a.statusIndex(v.ID))).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
						case 1:
							ui.Text(func() string {
								if v.GroupName == "" {
									return "未分组"
								}
								return v.GroupName
							}()).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
						case 2:
							ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
								ui.Text(v.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText)))
								copyChip(a, v.Name)
							})
						case 3:
							ui.Text(v.Host + ":" + strconv.Itoa(v.Port)).Style(s.Of(s.FontSize(12), s.TextColor(colText),
								s.Padding(2, 6), s.Radius(5), s.Background(colCodeBG), s.BorderWidth(1), s.BorderColor(colBorder)))
						case 4:
							online := v.Status == "online"
							fg, bg, label := colDangerText, colDangerSoft, "离线"
							if online {
								fg, bg, label = colAccentHover, colAccentSoft, "在线"
							}
							ui.Row().Style(s.Of(s.Gap(6), s.Padding(2, 8), s.Radius(999), s.Background(bg), s.Align(s.Center))).Children(func() {
								ui.Box().Style(s.Of(s.Width(7), s.Height(7), s.Radius(999), s.Background(fg)))
								ui.Text(label).Style(s.Of(s.FontSize(12), s.TextColor(fg)))
							})
						case 5:
							ui.Box().Style(s.Of(s.Width(28), s.Height(28), s.Radius(999), s.Align(s.Center), s.Justify(s.Center),
								s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSurface), s.Cursor(s.CursorPointer))).
								OnClick(func() { a.checkSingleStatus(v.ID) }).Children(func() {
								icon("refresh", 13, colTextMuted)
							})
						}
					}).Label("服务器状态")
				})
			})
		})
	}, nil)
}

// chipBtn 参考 .stat-chip 状态筛选按钮。
func chipBtn(label string, sel *ui.Signal[string], val string, fg, bg, border s.Color) ui.Element {
	isActive := func() bool { return sel.Get() == val }
	return ui.Box().Style(s.Of(s.Height(28), s.Padding(0, 10), s.Radius(999), s.BorderWidth(1),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
			if isActive() {
				return s.Of(s.Background(bg), s.BorderColor(border))
			}
			return s.Of(s.Background(colSurface), s.BorderColor(colBorder))
		}))).OnClick(func() { sel.Set(val) }).Children(func() {
		ui.Text(label).Style(s.Of(s.FontSize(12), s.TextColor(fg)))
	})
}

func (a *App) statusCounts() (total, online, offline int) {
	for _, v := range a.Statuses.Get() {
		total++
		if v.Status == "online" {
			online++
		} else {
			offline++
		}
	}
	return
}

func (a *App) statusIndex(id int64) int {
	for i, v := range a.Statuses.Peek() {
		if v.ID == id {
			return i + 1
		}
	}
	return 0
}

func (a *App) checkSingleStatus(id int64) {
	go func() {
		var st StatusItem
		if err := a.Client.Get("/api/status/"+strconv.FormatInt(id, 10), &st); err != nil {
			a.postError(err)
			return
		}
		a.schedule(func() {
			a.Statuses.Update(func(list []StatusItem) []StatusItem {
				out := make([]StatusItem, len(list))
				copy(out, list)
				for i := range out {
					if out[i].ID == id {
						out[i].Status = st.Status
						out[i].Message = st.Message
					}
				}
				return out
			})
		})
	}()
}

// importExportDialog 复刻 BatchOperations：580px 弹窗、380 宽紧凑头部 + 导出/导入分段切换。
func importExportDialog(a *App) {
	tabIdx := ui.NewSignal(0)
	exportResult := ui.NewSignal("")
	importResult := ui.NewSignal("")
	importPath := ui.NewSignal("")
	dialogFrameContract(dialogFrameOpts{
		open: a.ImportDialog, width: pxW(580),
		header: func() {
			segmentedTabs(tabIdx, []string{"导出", "导入"})
		},
		body: func() {
			ui.DynamicOn(tabIdx.Get, func(idx int) {
				if idx == 0 {
					ui.Column().Style(s.Of(s.Gap(12))).Children(func() {
						ui.Text("将分组、服务器、常用指令、服务统计导出为 JSON 文件并保存到 exports 目录，导出成功后会自动打开该目录。").
							Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted), s.LineHeight(1.65)))
						ui.Row().Style(s.Of(s.Gap(10))).Children(func() {
							dlgPrimaryButton("导出 JSON", func() {
								go func() {
									var resp map[string]any
									err := a.Client.Get("/api/export", &resp)
									if err != nil {
										a.postError(err)
										return
									}
									msg := "导出成功！文件：" + MapString(resp, "file") +
										" · 分组 " + MapString(resp, "groups") + " 个，服务器 " + MapString(resp, "servers") +
										" 台，常用指令分组 " + MapString(resp, "quick_command_groups") +
										" 个，常用指令 " + MapString(resp, "quick_commands") +
										" 条，服务统计 " + MapString(resp, "service_stats") + " 条"
									a.schedule(func() {
										exportResult.Set(msg)
										toast("导出成功，已打开导出目录")
									})
								}()
							})
						})
						ui.Show(func() bool { return exportResult.Get() != "" }, func() {
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Radius(8),
								s.Background(colAccentSoft), s.BorderWidth(1), s.BorderColor(colAccent))).Children(func() {
								icon("check", 18, colAccentHover)
								ui.Text(exportResult).Style(s.Of(s.FontSize(13), s.TextColor(colAccentHover), s.Grow(1)))
							})
						})
					})
				} else {
					ui.Column().Style(s.Of(s.Gap(12))).Children(func() {
						ui.Text("从 JSON 文件导入分组、服务器、常用指令与服务统计。导入将覆盖现有数据，请谨慎操作。").
							Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted), s.LineHeight(1.65)))
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(16), s.Gap(10), s.Radius(8),
							s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSidebar))).Children(func() {
							ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center))).Children(func() {
								ui.Button("选择 JSON 文件").Style(s.Of(s.Height(32), s.Padding(0, 14), s.FontSize(13),
									s.Radius(7), s.Background(colAccentSoft), s.TextColor(colAccentHover),
									s.BorderWidth(1), s.BorderColor(colAccent))).OnClick(func() {
									go func() {
										paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
											Title:   "选择 JSON 配置文件",
											Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
										})
										if err != nil || len(paths) == 0 {
											return
										}
										a.schedule(func() { importPath.Set(paths[0]) })
									}()
								})
								ui.Show(func() bool { return importPath.Get() != "" }, func() {
									ui.Text(filepath.Base(importPath.Get())).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
								})
							})
							ui.Text("仅支持 .json 文件，单次上传一个").Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
						})
						ui.Row().Style(s.Of(s.Gap(10))).Children(func() {
							dlgPrimaryButton("开始导入", func() {
								p := strings.TrimSpace(importPath.Peek())
								if p == "" {
									toast("请先选择文件")
									return
								}
								go func() {
									err := a.importConfigFile(p)
									a.postError(err)
									if err == nil {
										a.refreshGroups()
										a.refreshServers()
										a.schedule(func() {
											importResult.Set("导入成功！")
											toast("导入成功")
										})
									}
								}()
							})
						})
						ui.Show(func() bool { return importResult.Get() != "" }, func() {
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Radius(8),
								s.Background(colAccentSoft), s.BorderWidth(1), s.BorderColor(colAccent))).Children(func() {
								icon("check", 18, colAccentHover)
								ui.Text(importResult).Style(s.Of(s.FontSize(13), s.TextColor(colAccentHover), s.Grow(1)))
							})
						})
					})
				}
			})
		},
	})
}

type statItem struct {
	ID       int64  `json:"id"`
	ServerID int64  `json:"server_id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"`
	Remark   string `json:"remark"`
}

// serviceStatsDialog 复刻 ServiceStatsDialog：80% 宽，ServiceStatsPanel 布局（工具栏 + 表格 + 复制按钮）。
func serviceStatsDialog(a *App) {
	dialogFrame(a.StatsDialog, "服务统计", pctW(80), 90, func() { serviceStatsPanel(a, false) }, func() { dlgPrimaryButton("关闭", func() { a.StatsDialog.Set(false) }) })
}

func (a *App) statsView() {
	a.post = ui.Current().Post
	applyTheme(ui.Current(), a.Settings.Peek().AppTheme)
	ui.Column().Style(rootCol).Children(func() {
		a.windowTitle("服务状态监控", a.statsTarget.ServerName)
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16), s.Background(colSurface))).Children(func() { serviceStatsPanel(a, true) })
	})
}

func serviceStatsPanel(a *App, standalone bool) {
	formOpen := ui.NewSignal(false)
	formName := ui.NewSignal("")
	formHost := ui.NewSignal("")
	formPort := ui.NewSignal("22")
	formUser := ui.NewSignal("")
	formPass := ui.NewSignal("")
	formRemark := ui.NewSignal("")

	items := ui.NewSignalFunc([]statItem{}, nil)
	cell := func(value string) {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(4))).Children(func() {
			if value == "" {
				ui.Text("—")
				return
			}
			ui.Text(value).Style(s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(colText)))
			copyChip(a, value)
		})
	}
	editing := ui.NewSignal(int64(0))
	openForm := func(v statItem) {
		editing.Set(v.ID)
		formName.Set(v.Name)
		formHost.Set(v.Host)
		formPort.Set(strconv.Itoa(v.Port))
		formUser.Set(v.Username)
		formPass.Set(v.Password)
		formRemark.Set(v.Remark)
		formOpen.Set(true)
	}
	var serverID int64
	var serverName string
	if a.statsTarget != nil {
		serverID = a.statsTarget.ServerID
		serverName = a.statsTarget.ServerName
	}
	load := func() {
		go func() {
			var resp struct{ Data []statItem }
			err := a.Client.Get(withQuery("/api/service-stats", map[string]string{
				"server_id": strconv.FormatInt(serverID, 10),
			}), &resp)
			if err != nil {
				a.postError(err)
				return
			}
			a.schedule(func() { items.Set(resp.Data) })
		}()
	}
	if a.statsTarget != nil {
		load()
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12))).Children(func() {
		// 工具栏：当前服务器 + 添加
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(10))).Children(func() {
			ui.Text(func() string {
				if serverName == "" {
					return "当前服务器：—"
				}
				return "当前服务器：" + serverName
			}()).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
			ui.Spacer()
			if standalone {
				pin := ui.NewSignal(false)
				ui.Dynamic(func() {
					label := "置顶"
					if pin.Get() {
						label = "取消置顶"
					}
					dlgDefaultButton(label, func() {
						if a.win != nil {
							pin.Set(!pin.Peek())
							a.win.SetAlwaysOnTop(pin.Peek())
						}
					})
				})
			}
			dlgPrimaryButton("+ 添加", func() { openForm(statItem{Port: 22}) })
		})
		dlgTableWrap(func() {
			ui.Dynamic(func() {
				list := items.Get()
				if len(list) == 0 {
					dlgEmpty("暂无服务，点击右上角添加")
					return
				}
				cols := []ui.TableColumn{
					{Title: "服务名", Width: 0, MinWidth: 120},
					{Title: "HOST", Width: 0, MinWidth: 140},
					{Title: "端口", Width: 110, Align: s.Center},
					{Title: "用户名", Width: 0, MinWidth: 100},
					{Title: "密码", Width: 0, MinWidth: 150},
					{Title: "备注", MinWidth: 100},
					{Title: "操作", Width: 120, Align: s.Center},
				}
				ui.Table(list, func(v statItem) int64 { return v.ID }, cols, func(v statItem, col int) {
					switch col {
					case 0:
						ui.Text(v.Name).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					case 1:
						cell(v.Host)
					case 2:
						cell(strconv.Itoa(v.Port))
					case 3:
						cell(v.Username)
					case 4:
						cell(v.Password)
					case 5:
						ui.Text(v.Remark).Style(s.SingleLine(true)).Tooltip(v.Remark)
					case 6:
						ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
							toolButton("编辑", func() { openForm(v) })
							toolButton("删除", func() {
								confirmDialog(ui.NewSignal(true), "删除服务", "确定删除「"+v.Name+"」吗？", "删除", func() {
									go func() {
										err := a.Client.Delete(withQuery("/api/service-stats", map[string]string{"id": strconv.FormatInt(v.ID, 10), "server_id": strconv.FormatInt(serverID, 10)}), nil)
										if err != nil {
											a.postError(err)
											return
										}
										load()
									}()
								})
							})
						})
					}
				}).Label("服务统计列表")
			})
		})
	})
	// 添加服务表单
	ui.Dialog(formOpen, func(panel ui.Element) {
		panel.Style(s.Of(pxW(520).attr(), s.Padding(0), s.Radius(12), s.Overflow(s.Clip),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder)))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 20), s.Background(colSidebar),
			s.Justify(s.SpaceBetween), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Text(func() string {
				if editing.Get() > 0 {
					return "编辑服务"
				}
				return "添加服务"
			}).Style(titleSt)
			ui.Text("×").Style(s.Of(s.FontSize(18), s.TextColor(colTextMuted), s.Cursor(s.CursorPointer))).
				OnClick(func() { formOpen.Set(false) })
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(14))).Children(func() {
			formRow("服务名", func() {
				ui.TextInput(formName).Placeholder("如：MySQL").Style(inputSt)
			})
			ui.Row().Style(s.Of(s.Gap(12))).Children(func() {
				field("HOST", formHost, "如：127.0.0.1")
				field("端口", formPort, "22")
			})
			formRow("用户名", func() {
				ui.TextInput(formUser).Placeholder("可选").Style(inputSt)
			})
			formRow("密码", func() {
				ui.TextInput(formPass).Placeholder("可选").Style(inputSt)
			})
			formRow("备注", func() {
				ui.TextArea(formRemark).Placeholder("可选").Style(s.Of(s.Width(s.Fill), s.MinHeight(70)))
			})
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Justify(s.End), s.Background(colSidebar),
			s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
			dlgDefaultButton("取消", func() { formOpen.Set(false) })
			dlgPrimaryButton("保存", func() {
				p, _ := strconv.Atoi(formPort.Peek())
				payload := map[string]any{
					"id": editing.Peek(), "server_id": serverID, "name": formName.Peek(),
					"host": formHost.Peek(), "port": p, "username": formUser.Peek(),
					"password": formPass.Peek(), "remark": formRemark.Peek(),
				}
				method := "POST"
				if editing.Peek() > 0 {
					method = "PUT"
				}
				go func() {
					err := a.Client.Call(method, "/api/service-stats", payload, nil)
					a.postError(err)
					a.schedule(func() {
						if err == nil {
							formOpen.Set(false)
							load()
						}
					})
				}()
			})
		})
	})
}
