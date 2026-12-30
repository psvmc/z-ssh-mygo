package appui

import (
	"path"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

const composeDefault = "/data/tools/docker-compose-root"

func composeActions(status string) []string {
	switch status {
	case "stopped":
		return []string{"Start", "Down", "Build"}
	case "up", "partial":
		return []string{"Down", "Stop", "Build"}
	case "down":
		return []string{"试运行", "UP", "Build"}
	case "unknown":
		return []string{"试运行", "UP", "Down", "Start", "Stop", "Build"}
	default:
		return []string{"试运行", "UP", "Down", "Build"}
	}
}

func composeButtons(status string, onAction func(string)) {
	ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
		for _, label := range composeActions(status) {
			run := func() {
				onAction(label)
			}
			kind := btnDefault
			switch label {
			case "UP", "Start":
				kind = btnSuccess
			case "Down":
				kind = btnWarning
			case "Stop":
				kind = btnDanger
			case "Build":
				kind = btnInfo
			}
			listButton(label, kind, run)
		}
	})
}

func composeCommand(file, label string) string {
	sub := map[string]string{"试运行": "up", "UP": "up -d", "Down": "down", "Start": "start", "Stop": "stop", "Build": "build"}[label]
	if sub == "" || !path.IsAbs(file) || strings.ContainsAny(file, "\r\n\x00") {
		return ""
	}
	quote := func(v string) string { return "'" + strings.ReplaceAll(v, "'", "'\\''") + "'" }
	args := " -f " + quote(path.Base(file)) + " " + sub
	return "cd -- " + quote(path.Dir(file)) + " && (docker compose" + args + " || docker-compose" + args + ")"
}

func dockerTerminal(t *TerminalTab, sid, cmd string) {
	if cmd == "" || t.SessionID != sid || sid == "" || t.Status.Peek() != "connected" {
		toast("终端未连接或命令无效")
		return
	}
	if err := t.rawSend(cmd + "\r"); err != nil {
		toastError(err)
		return
	}
	t.dialogOpen.Set("")
}

// dockerFolder 复刻参考项目「选择 Compose 根路径」弹窗：内嵌 MigrateBrowserPanel
// 的 pick-dir 模式，底部左侧显示当前目录、右侧「取消 / 选择此文件夹」。
func dockerFolder(a *App, sid, start string, choose func(string)) {
	open := ui.NewSignal(true)
	session := ui.NewSignal(sid)
	b := newRemoteBrowser(a, session, "浏览远程文件夹", true, false)
	b.noSession = "请先连接服务器"

	// 根路径不可访问时回退到用户主目录（参考 openFolderPicker）
	first := start
	if first == "" {
		first = "/"
	}
	go func() {
		var probe struct {
			Path     string `json:"path"`
			HomePath string `json:"home_path"`
		}
		if err := a.Client.Get(withQuery("/api/ssh/files", map[string]string{"session_id": sid, "path": first}), &probe); err != nil {
			var home struct {
				Path     string `json:"path"`
				HomePath string `json:"home_path"`
			}
			if e := a.Client.Get(withQuery("/api/ssh/files", map[string]string{"session_id": sid}), &home); e == nil {
				if home.HomePath != "" {
					first = home.HomePath
				} else if home.Path != "" {
					first = home.Path
				} else {
					first = "/"
				}
			} else {
				first = "/"
			}
		}
		a.schedule(func() { b.load(first) })
	}()

	dialogFrameContract(dialogFrameOpts{
		open: open, title: "选择文件夹", width: pxW(620), height: 86, limitHeight: 520, bodyPad: 12,
		body: func() { b.view() },
		actions: func() {
			ui.Text(func() string {
				if v := b.path.Get(); v != "" {
					return "当前目录：" + v
				}
				return "当前目录：/"
			}).Style(s.Of(monoSt, s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true),
				s.TextColor(colTextMuted))).Tooltip(func() string { return b.path.Get() })
			dlgDefaultButton("取消", func() { open.Set(false) })
			dlgPrimaryButton("选择此文件夹", func() {
				choose(normRemoteDir(b.path.Peek()))
				open.Set(false)
			}).Disabled(func() bool { return b.path.Get() == "" || b.loading.Get() })
		},
	})
}

// 先从本地 SQLite 读取已保存的路径，再允许首次搜索，避免默认值覆盖用户设置。
func composeRootSetting(a *App, serverID int64) (*ui.Signal[string], func()) {
	if serverID <= 0 {
		return ui.NewSignal(composeDefault), func() {}
	}
	var resp struct{ Root string }
	err := a.Client.Get(withQuery("/api/compose-root", map[string]string{
		"server_id": strconv.FormatInt(serverID, 10),
	}), &resp)
	if err != nil {
		a.postError(err)
	}
	saved := composeDefault
	if path.IsAbs(resp.Root) {
		saved = normRemoteDir(resp.Root)
	}
	root := ui.NewSignal(saved)
	var cancel func()
	save := func() {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		raw := strings.TrimSpace(root.Peek())
		if !path.IsAbs(raw) {
			return
		}
		dir := normRemoteDir(raw)
		if dir == saved {
			return
		}
		if err := a.Client.Post("/api/compose-root", map[string]any{"server_id": serverID, "root": dir}, nil); err != nil {
			a.postError(err)
			return
		}
		saved = dir
	}
	ui.Watch(root.Get, func(value, _ string) {
		if cancel != nil {
			cancel()
			cancel = nil
		}
		if value != saved && path.IsAbs(strings.TrimSpace(value)) {
			cancel = ui.Current().After(600*time.Millisecond, save)
		}
	})
	ui.OnCleanup(save)
	return root, save
}

func newComposePanel(a *App, t *TerminalTab) (func(), func(bool)) {
	sid := t.SessionID
	root, saveRoot := composeRootSetting(a, t.ServerID)
	activeRoot := ui.NewSignal(root.Peek())
	filter := ui.NewSignal("")
	files := ui.NewSignalFunc([]terminal.DockerComposeFile{}, nil)
	status := ui.NewSignal("")
	searched := ui.NewSignal(false)
	var seq int
	load := func(fresh bool) {
		if sid == "" {
			status.Set("请先连接服务器")
			return
		}
		dir := normRemoteDir(root.Peek())
		if !path.IsAbs(strings.TrimSpace(root.Peek())) {
			toast("请输入绝对路径")
			return
		}
		seq++
		request := seq
		status.Set("正在搜索…")
		filter.Set("")
		root.Set(dir)
		activeRoot.Set(dir)
		saveRoot()
		q := map[string]string{"session_id": sid, "root": dir}
		if fresh {
			q["fresh"] = "1"
		}
		go func() {
			var res struct{ Files []terminal.DockerComposeFile }
			err := a.Client.Get(withQuery("/api/ssh/docker/compose", q), &res)
			a.schedule(func() {
				if request != seq || t.SessionID != sid {
					return
				}
				if err != nil {
					status.Set(err.Error())
					files.Set(nil)
					searched.Set(true)
					return
				}
				list := res.Files
				if list == nil {
					list = []terminal.DockerComposeFile{}
				}
				files.Set(list)
				searched.Set(true)
				status.Set("")
				if len(list) == 0 {
					toast("未找到 Compose 配置文件")
				}
			})
		}()
	}
	search := func() { load(true) }

	// composeRelativePath 参考 DockerComposePanel.vue；root 由调用方以快照传入，避免在构建期读信号。
	relative := func(rt, full string) string {
		rt = normRemoteDir(rt)
		f := normRemoteDir(full)
		if f == "" {
			return ""
		}
		if f == rt {
			return path.Base(f)
		}
		if strings.HasPrefix(f, rt+"/") {
			return strings.TrimPrefix(f, rt+"/")
		}
		return f
	}

	view := func() {
		// 工具栏：根路径输入 + 选择文件夹 + 搜索
		dlgToolbar(func() {
			ui.Row().Style(s.Of(s.Height(32), s.Grow(1), s.MinWidth(120), s.Radius(8), s.Align(s.Center),
				s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Clip))).Children(func() {
				ui.Box().Style(s.Of(s.Height(s.Fill), s.Padding(0, 12), s.Align(s.Center), s.Justify(s.Center), s.Shrink(0),
					s.Background(colMuted), s.BorderWidth(0, 1, 0, 0), s.BorderColor(colBorder))).Children(func() {
					ui.Text("根路径").Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
				})
				ui.TextInput(root).Placeholder("根路径，例如 " + composeDefault).OnSubmit(search).
					Style(s.Of(monoSt, s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 10),
						s.FontSize(12), s.BorderWidth(0), s.Background(s.Transparent)))
			})
			dlgDefaultButton("选择文件夹", func() {
				dockerFolder(a, sid, normRemoteDir(root.Peek()), func(v string) {
					root.Set(v)
					search()
				})
			})
			dlgPrimaryButton("搜索", search)
		})
		// 过滤行：过滤 Compose 路径… + n / total
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Shrink(0))).Children(func() {
			dlgSearchInput(filter, "过滤 Compose 路径…", 0)
			dlgDefaultButton("刷新", search)
			ui.Dynamic(func() {
				list := files.Get()
				kw := strings.TrimSpace(filter.Get())
				if kw == "" || !searched.Get() || len(list) == 0 {
					return
				}
				ui.Textf("%d / %d", len(filterComposeFiles(list, kw)), len(list)).
					Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.Shrink(0)))
			})
		})
		dlgTableWrap(func() {
			ui.Dynamic(func() {
				list := files.Get()
				rootSnap := activeRoot.Get()
				shown := filterComposeFiles(list, strings.TrimSpace(filter.Get()))
				indexes := map[string]int{}
				for i, f := range shown {
					indexes[f.Path] = i + 1
				}
				ui.Table(shown, func(f terminal.DockerComposeFile) string { return f.Path }, []ui.TableColumn{
					{Title: "#", Width: 52, Align: s.Center},
					{Title: "Compose 路径", Width: 0},
					{Title: "状态", Width: 100, Align: s.Center},
					{Title: "容器", Width: 72, Align: s.Center},
					{Title: "操作", Width: 380, Align: s.Center},
				}, func(f terminal.DockerComposeFile, col int) {
					switch col {
					case 0:
						ui.Text(strconv.Itoa(indexes[f.Path])).Style(subtleSt)
					case 1:
						ui.Text(relative(rootSnap, f.Path)).Style(s.Of(s.SingleLine(true), s.TextColor(colText),
							s.Cursor(s.CursorPointer))).Tooltip(f.Path).OnPointer(func(e ui.PointerEvent) {
							if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
								go func() {
									err := a.Client.Post(withQuery("/api/ssh/edit", map[string]string{"session_id": sid, "path": f.Path}), nil, nil)
									a.postError(err)
								}()
							}
						})
					case 2:
						switch f.Status {
						case "up":
							dlgTag("运行中", colAccentHover, colAccentSoft)
						case "partial":
							dlgTag("部分运行", colWarningText, colWarningSoft)
						case "stopped":
							dlgTag("已停止", colDangerText, colDangerSoft)
						case "down":
							dlgTag("已关闭", colTextMuted, colSidebar)
						default:
							dlgTag("未知", colTextMuted, colSidebar)
						}
					case 3:
						color := colText
						if f.Status == "partial" {
							color = colWarningText
						}
						ui.Textf("%d / %d", f.Running, f.Total).Style(s.Of(s.FontSize(13), s.TextColor(color)))
					case 4:
						composeButtons(f.Status, func(label string) {
							cmd := composeCommand(f.Path, label)
							confirmDialog(ui.NewSignal(true), label, "将在终端执行并关闭 Docker 管理窗口。\n"+cmd, "执行", func() { dockerTerminal(t, sid, cmd) })
						})
					}
				}).Label("Compose 文件")
				if len(shown) == 0 {
					msg := status.Get()
					if msg == "" {
						switch {
						case !searched.Get():
							msg = "请输入根路径后搜索包含 compose 的 .yml / .yaml 文件"
						case strings.TrimSpace(filter.Get()) != "" && len(list) > 0:
							msg = "无匹配的 Compose 配置"
						default:
							msg = "未找到 Compose 配置文件"
						}
					}
					dlgEmpty(msg)
				}
			})
		})
	}
	return view, load
}

// filterComposeFiles 复刻 filterByLocalKeyword + matchComposeFilter。
func filterComposeFiles(list []terminal.DockerComposeFile, keyword string) []terminal.DockerComposeFile {
	kw := strings.ToLower(strings.TrimSpace(keyword))
	out := make([]terminal.DockerComposeFile, 0, len(list))
	for _, f := range list {
		if kw == "" || strings.Contains(strings.ToLower(f.Path+" "+f.Status+" "+f.Name+" "+f.Dir), kw) {
			out = append(out, f)
		}
	}
	return out
}
