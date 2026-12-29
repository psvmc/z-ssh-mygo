package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"time"
	"z-ssh-mygo/backend/internal/terminal"
)

// dockerService Docker 服务条目。
type dockerService struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Status    string `json:"status"`
	Image     string `json:"image"`
	Ports     string `json:"ports"`
	Memory    string `json:"memory"`
	CreatedAt string `json:"created_at"`
}

// dockerImage Docker 镜像条目。
type dockerImage struct {
	ID        string `json:"id"`
	Name      string `json:"repository"`
	Tag       string `json:"tag"`
	Image     string `json:"image"`
	Size      string `json:"size"`
	CreatedAt string `json:"created_at"`
	InUse     bool   `json:"in_use"`
}

func toolLink(label string, color s.Color, fn func()) ui.Element {
	return ui.Button(label).Style(s.Of(s.Background(s.Transparent), s.TextColor(color), s.FontSize(12), s.Padding(4), s.Cursor(s.CursorPointer))).OnClick(fn)
}
func dockerCell(display, value string) {
	ui.Text(display).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true), s.Cursor(s.CursorPointer))).Tooltip(value).OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
			ui.Current().WriteClipboard(value)
			toast("已复制")
		}
	})
}
func (v dockerImage) displayName() string {
	if v.Name == "" {
		return v.ID
	}
	if v.Tag != "" && v.Tag != "<none>" {
		return v.Name + ":" + v.Tag
	}
	return v.Name
}
func dockerTime(v string) string {
	if len(v) >= 19 && v[4] == '-' && v[7] == '-' && v[13] == ':' {
		return v[:10] + " " + v[11:19]
	}
	return v
}
func dockerRunning(v dockerService) bool {
	status := strings.TrimSpace(v.Status)
	if v.Kind == "swarm" {
		n, _, ok := strings.Cut(status, "/")
		count, _ := strconv.Atoi(n)
		return ok && count > 0
	}
	return strings.EqualFold(status, "up") || strings.HasPrefix(strings.ToLower(status), "up ")
}
func dockerPrune(a *App, sid string, load func()) {
	open := ui.NewSignal(true)
	tags, cache := ui.NewSignal(false), ui.NewSignal(true)
	modalDialog(open, "自动清理", 460, func() {
		ui.Text("自动清理将删除未使用的镜像且不可恢复，是否确认？").Style(labelSt)
		ui.Checkbox(tags, "同时删除未使用的带标签镜像")
		ui.Checkbox(cache, "清理构建缓存")
	}, func() {
		dlgDefaultButton("取消", func() { open.Set(false) })
		dlgDangerButton("确认清理", func() {
			open.Set(false)
			body := map[string]any{"session_id": sid, "unused_tags": tags.Peek(), "build_cache": cache.Peek()}
			go func() {
				var resp struct{ Message, Output string }
				err := a.Client.Post("/api/ssh/docker/prune", body, &resp)
				a.schedule(func() {
					if err != nil {
						toastError(err)
						return
					}
					load()
					toolResult("清理结果", resp.Message+"\n"+resp.Output)
				})
			}()
		})
	})
}
func toolResult(title, text string) {
	open := ui.NewSignal(true)
	dialogFrame(open, title, pctW(96), 92, func() { ui.TextArea(ui.NewSignal(text)).Style(s.Of(s.Width(s.Fill), s.Grow(1))) }, func() { dlgDefaultButton("关闭", func() { open.Set(false) }) })
}
func dockerManageDialog(app *App, t *TerminalTab, panel ui.Element) {
	sessionID := t.SessionID
	tab := ui.NewSignal(0)
	load := ui.NewSignal(false)
	services := ui.NewSignalFunc([]dockerService{}, nil)
	images := ui.NewSignalFunc([]dockerImage{}, nil)
	filter, imageFilter, keyword := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	updated := ui.NewSignal("")
	compose, find := newComposePanel(app, t)
	mirrors, refreshMirrors := newMirrorPanel(app, sessionID)
	var generation int
	loadData := func() {
		if sessionID == "" {
			return
		}
		generation++
		id := generation
		load.Set(true)
		q := map[string]string{"session_id": sessionID}
		go func() {
			var resp struct {
				Data struct {
					Services []dockerService
					Images   []dockerImage
				}
			}
			err := app.Client.Get(withQuery("/api/ssh/docker", q), &resp)
			app.schedule(func() {
				if id != generation || t.SessionID != sessionID {
					return
				}
				load.Set(false)
				if err != nil {
					toastError(err)
					return
				}
				services.Set(resp.Data.Services)
				images.Set(resp.Data.Images)
				updated.Set("更新于 " + time.Now().Format("15:04:05"))
			})
			if err != nil {
				return
			}
			var mem struct {
				Data []terminal.DockerServiceMemory
			}
			if err := app.Client.Get(withQuery("/api/ssh/docker/memory", q), &mem); err != nil {
				return
			}
			app.schedule(func() {
				if id != generation || t.SessionID != sessionID {
					return
				}
				values := map[string]string{}
				for _, v := range mem.Data {
					values[v.Kind+":"+v.ID] = v.Memory
				}
				rows := append([]dockerService(nil), services.Peek()...)
				for i, v := range rows {
					if m := values[v.Kind+":"+v.ID]; m != "" {
						rows[i].Memory = m
					}
				}
				services.Set(rows)
			})
		}()
	}
	action := func(v dockerService, act, label string) {
		confirmDialog(ui.NewSignal(true), label+"确认", "确定"+label+" "+v.Name+" 吗？", label, func() {
			replicas := 1
			if _, num, ok := strings.Cut(v.Status, "/"); ok {
				if n, err := strconv.Atoi(num); err == nil && n > 0 {
					replicas = n
				}
			}
			go func() {
				err := app.Client.Post("/api/ssh/docker/action", map[string]any{"session_id": sessionID, "name": v.Name, "kind": v.Kind, "id": v.ID, "action": act, "replicas": replicas}, nil)
				app.schedule(func() {
					if err != nil {
						toastError(err)
						return
					}
					toast(label + "成功")
					loadData()
				})
			}()
		})
	}
	refresh := func() {
		switch tab.Peek() {
		case 0:
			find(true)
		case 4:
			refreshMirrors()
		default:
			loadData()
		}
	}
	ui.Watch(tab.Get, func(idx, prev int) {
		switch idx {
		case 0:
			find(false)
		case 4:
			refreshMirrors()
		default:
			if updated.Peek() == "" && !load.Peek() {
				loadData()
			}
		}
	})
	dialogFrameSwitchTool(panel, "Docker 管理", tab, []string{"Compose 管理", "服务管理", "镜像管理", "镜像拉取", "镜像源"}, func() {
		ui.DynamicOn(tab.Get, func(idx int) {
			switch idx {
			case 0:
				compose()
			case 1:
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
					dlgSearchInput(filter, "过滤名称、镜像、状态、端口…", 0)
					ui.Dynamic(func() { ui.Textf("共 %d 项", len(services.Get())).Style(subtleSt) })
				})
				dlgTableWrap(func() {
					cols := []ui.TableColumn{
						{Title: "#", Width: 46},
						{Title: "名称", Width: 0, MinWidth: 120},
						{Title: "镜像", Width: 0, MinWidth: 112},
						{Title: "状态", Width: 90, Align: s.Center},
						{Title: "端口", Width: 72, Align: s.Center},
						{Title: "内存", Width: 104}, {Title: "创建时间", MinWidth: 132},
						{Title: "操作", Width: 188, Align: s.Center},
					}
					ui.Dynamic(func() {
						if load.Get() {
							dlgEmpty("加载中…")
							return
						}
						list := services.Get()
						q := strings.ToLower(strings.TrimSpace(filter.Get()))
						shown := make([]dockerService, 0, len(list))
						for _, it := range list {
							if q == "" || strings.Contains(strings.ToLower(it.Name+" "+it.Image+" "+it.Status+" "+it.Ports), q) {
								shown = append(shown, it)
							}
						}

						ui.Table(shown, func(v dockerService) string { return v.Kind + "|" + v.ID }, cols, func(v dockerService, col int) {
							switch col {
							case 0:
								ui.Text(strconv.Itoa(dockerIndex(shown, v))).Style(subtleSt)
							case 1:
								dockerCell(v.Name, v.Name)
							case 2:
								dockerCell(v.Image, v.Image)
							case 3:
								running := dockerRunning(v)
								if running {
									dlgTag("运行中", colAccentHover, colAccentSoft).Tooltip(v.Status)
								} else {
									dlgTag("已停止", colDangerText, colDangerSoft).Tooltip(v.Status)
								}
							case 4:
								n := 0
								for _, p := range strings.Split(v.Ports, ",") {
									if strings.TrimSpace(p) != "" {
										n++
									}
								}
								ui.Textf("%d", n).Style(labelSt).Tooltip(v.Ports)
							case 5:
								ui.Text(v.Memory).Style(subtleSt).Tooltip(v.Memory)
							case 6:
								ui.Text(dockerTime(v.CreatedAt)).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.SingleLine(true))).Tooltip(v.CreatedAt)
							case 7:
								ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
									toolLink("日志", colInfoText, func() { dockerLogs(app, sessionID, v) })
									if dockerRunning(v) {
										toolLink("停止", colWarningText, func() { action(v, "stop", "停止") })
										toolLink("重启", colAccentHover, func() { action(v, "restart", "重启") })
									} else {
										toolLink("启动", colAccentHover, func() { action(v, "start", "启动") })
										if v.Kind == "container" {
											toolLink("删除", colDangerText, func() { action(v, "delete", "删除") })
										}
									}
								})
							}
						}).Label("Docker 服务")
						if len(shown) == 0 {
							if q != "" {
								dlgEmpty("无匹配的服务")
							} else {
								dlgEmpty("暂无 Docker 服务或容器")
							}
						}
					})
				})
			case 2:
				dlgToolbar(func() { dlgSearchInput(imageFilter, "过滤镜像名、标签、ID、大小…", 0) })
				dlgTableWrap(func() {
					cols := []ui.TableColumn{
						{Title: "#", Width: 52},
						{Title: "镜像", Width: 0, MinWidth: 240},
						{Title: "标签", Width: 120},
						{Title: "镜像 ID", Width: 132},
						{Title: "大小", Width: 100},
						{Title: "创建时间", Width: 0, MinWidth: 170},
						{Title: "操作", Width: 90, Align: s.Center},
					}
					ui.Dynamic(func() {
						if load.Get() {
							dlgEmpty("加载中…")
							return
						}
						list := []dockerImage{}
						q := strings.ToLower(strings.TrimSpace(imageFilter.Get()))
						for _, v := range images.Get() {
							if strings.Contains(strings.ToLower(v.displayName()+" "+v.Tag+" "+v.ID+" "+v.Size), q) {
								list = append(list, v)
							}
						}

						ui.Table(list, func(v dockerImage) string { return v.ID + v.Name + v.Tag }, cols, func(v dockerImage, col int) {
							switch col {
							case 0:
								ui.Text(strconv.Itoa(dockerImageIndex(list, v))).Style(subtleSt)
							case 1:
								dockerCell(v.displayName(), v.displayName())
							case 2:
								ui.Text(v.Tag).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
							case 3:
								dockerCell(shortID(v.ID), v.ID)
							case 4:
								ui.Text(v.Size).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
							case 5:
								ui.Text(dockerTime(v.CreatedAt)).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
							case 6:
								if v.InUse {
									ui.Text("使用中").Style(subtleSt)
									return
								}
								coloredToolButton("删除", colDangerText, colSurface, colSurface, func() {
									ask := ui.NewSignal(true)
									confirmDialog(ask, "确认删除", "确定删除镜像 "+v.Name+":"+v.Tag+" 吗？", "删除", func() {
										go func() {
											err := app.Client.Post("/api/ssh/docker/image/delete", map[string]any{
												"session_id": sessionID, "id": v.ID, "repository": v.Name, "tag": v.Tag,
											}, nil)
											app.postError(err)
											if err == nil {
												app.schedule(func() {
													toast("镜像已删除")
													loadData()
												})
											}
										}()
									})
								})
							}
						}).Label("Docker 镜像")
						if len(list) == 0 {
							if q != "" {
								dlgEmpty("无匹配的镜像")
							} else {
								dlgEmpty("暂无镜像")
							}
						}
					})
				})

			case 3:
				dockerPullPanel(app, t, sessionID, images, keyword)
			case 4:
				mirrors()
			}
		})
	}, func() {
		ui.Show(func() bool { return tab.Get() != 0 && tab.Get() != 4 }, func() { ui.Text(updated).Style(subtleSt) })
		ui.Spacer()
		ui.Show(func() bool { return tab.Get() == 2 }, func() { dlgDefaultButton("自动清理", func() { dockerPrune(app, sessionID, loadData) }) })
		dlgDefaultButton("刷新", refresh)
		dlgPrimaryButton("关闭", func() { t.dialogOpen.Set("") })
	})
}
func dockerIndex(list []dockerService, v dockerService) int {
	for i, it := range list {
		if it.ID == v.ID && it.Kind == v.Kind {
			return i + 1
		}
	}
	return 0
}

func dockerImageIndex(list []dockerImage, v dockerImage) int {
	for i, it := range list {
		if it.ID == v.ID && it.Name == v.Name && it.Tag == v.Tag {
			return i + 1
		}
	}
	return 0
}

func shortID(id string) string {
	if len(id) > 12 {
		return id[:12]
	}
	return id
}
