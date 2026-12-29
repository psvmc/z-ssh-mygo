package appui

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/terminal"
)

const composeDefault = "/data/tools/docker-compose-root"

func composeActions(status string) []string {
	var labels []string
	if status != "up" && status != "partial" {
		labels = append(labels, "试运行", "UP")
	}
	if status != "down" {
		labels = append(labels, "Down")
	}
	if status == "stopped" || status == "unknown" {
		labels = append(labels, "Start")
	}
	if status == "up" || status == "partial" || status == "unknown" {
		labels = append(labels, "Stop")
	}
	return append(labels, "Build")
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

func dockerFolder(a *App, sid, start string, choose func(string)) {
	open := ui.NewSignal(true)
	current := ui.NewSignal("/")
	folders := ui.NewSignalFunc([]FileItem{}, nil)
	message := ui.NewSignal("")
	var seq int
	load := func(dir string) {
		if sid == "" {
			message.Set("请先连接服务器")
			return
		}
		seq++
		id := seq
		message.Set("加载中…")
		go func() {
			var res struct {
				Files []FileItem
				Path  string
			}
			err := a.Client.Get(withQuery("/api/ssh/files", map[string]string{"session_id": sid, "path": dir}), &res)
			a.schedule(func() {
				if !open.Peek() || seq != id {
					return
				}
				if err != nil {
					message.Set(err.Error())
					return
				}
				message.Set("")
				current.Set(res.Path)
				list := []FileItem{}
				for _, f := range res.Files {
					if f.IsDir {
						list = append(list, f)
					}
				}
				folders.Set(list)
			})
		}()
	}
	dialogFrame(open, "选择 Compose 根路径", pctW(55), 68, func() {
		dlgToolbar(func() {
			toolButton("根目录", func() { load("/") })
			toolButton("上一级", func() { load(path.Dir(current.Peek())) })
			ui.Text(current).Style(s.Of(s.Grow(1), s.SingleLine(true)))
		})
		ui.Text(message).Style(subtleSt)
		ui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill))).Children(func() {
			ui.Dynamic(func() {
				for _, f := range folders.Get() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer))).OnClick(func() { load(f.Path) }).Children(func() { icon("folder", 16, colAccent); ui.Text(f.Name).Style(labelSt) })
				}
			})
		})
		openLoad(func() { load(start) })
	}, func() {
		dlgDefaultButton("取消", func() { open.Set(false) })
		dlgPrimaryButton("选择此文件夹", func() { choose(current.Peek()); open.Set(false) }).Disabled(func() bool { return message.Get() != "" })
	})
}

func newComposePanel(a *App, t *TerminalTab) (func(), func(bool)) {
	sid := t.SessionID
	pref := filepath.Join(database.DataDir(), fmt.Sprintf("compose-root-%d.txt", t.ServerID))
	base := composeDefault
	if b, err := os.ReadFile(pref); err == nil && path.IsAbs(string(b)) {
		base = string(b)
	}
	root := ui.NewSignal(base)
	filter := ui.NewSignal("")
	files := ui.NewSignalFunc([]terminal.DockerComposeFile{}, nil)
	status := ui.NewSignal("")
	var seq int
	load := func(fresh bool) {
		if sid == "" {
			status.Set("请先连接服务器")
			return
		}
		dir := path.Clean(strings.TrimSpace(root.Peek()))
		if !path.IsAbs(dir) {
			toast("请输入绝对路径")
			return
		}
		seq++
		request := seq
		status.Set("正在搜索…")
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
					return
				}
				base = dir
				if fresh && t.ServerID > 0 {
					if e := os.WriteFile(pref, []byte(dir), 0600); e != nil {
						toastError(e)
					}
				}
				files.Set(res.Files)
				status.Set("")
			})
		}()
	}
	search := func() { load(true) }
	view := func() {
		dlgToolbar(func() {
			ui.Text("根路径").Style(labelSt)
			ui.TextInput(root).Placeholder("根路径，例如 " + composeDefault).OnSubmit(search).Style(s.Of(s.Grow(1), s.MinWidth(90)))
			dlgDefaultButton("选择文件夹", func() { dockerFolder(a, sid, root.Peek(), func(v string) { root.Set(v); search() }) })
			dlgPrimaryButton("搜索", search)
			dlgSearchInput(filter, "过滤 Compose 路径…", 220)
		})
		dlgTableWrap(func() {
			ui.Dynamic(func() {
				list := files.Get()
				q := strings.ToLower(strings.TrimSpace(filter.Get()))
				shown := []terminal.DockerComposeFile{}
				for _, f := range list {
					if strings.Contains(strings.ToLower(f.Path+" "+f.Status+" "+f.Name+" "+f.Dir), q) {
						shown = append(shown, f)
					}
				}
				indexes := map[string]int{}
				for i, f := range shown {
					indexes[f.Path] = i + 1
				}
				ui.Table(shown, func(f terminal.DockerComposeFile) string { return f.Path }, []ui.TableColumn{{Title: "#", Width: 48}, {Title: "Compose 路径", MinWidth: 140}, {Title: "状态", Width: 100}, {Title: "容器", Width: 72}, {Title: "操作", Width: 380, Align: s.Center}}, func(f terminal.DockerComposeFile, col int) {
					switch col {
					case 0:
						ui.Text(strconv.Itoa(indexes[f.Path])).Style(subtleSt)
					case 1:
						ui.Text(strings.TrimPrefix(f.Path, strings.TrimRight(base, "/")+"/")).Style(s.Of(s.SingleLine(true), s.TextColor(colText), s.Cursor(s.CursorPointer))).Tooltip(f.Path).OnPointer(func(e ui.PointerEvent) {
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
						ui.Textf("%d / %d", f.Running, f.Total)
					case 4:
						ui.Row().Style(s.Gap(5)).Children(func() {
							for _, label := range composeActions(f.Status) {
								run := func() {
									cmd := composeCommand(f.Path, label)
									confirmDialog(ui.NewSignal(true), "Compose · "+label, "将在终端执行并关闭 Docker 管理窗口。\n"+cmd, "执行", func() { dockerTerminal(t, sid, cmd) })
								}
								fg, bg := colText, colSurface
								switch label {
								case "UP":
									fg, bg = colInfoText, colInfoSoft
								case "Down":
									fg, bg = colWarningText, colWarningSoft
								case "Start":
									fg, bg = colAccentHover, colAccentSoft
								case "Stop":
									fg, bg = colDangerText, colDangerSoft
								}
								coloredToolButton(label, fg, bg, colBorder, run).Style(s.Of(s.Padding(0, 8), s.FontSize(12), s.MinHeight(28), s.Background(bg), s.TextColor(fg), s.Radius(6)))
							}
						})
					}
				}).Label("Compose 文件")
				if len(shown) == 0 {
					msg := status.Get()
					if msg == "" {
						msg = "未找到 Compose 配置文件"
						if len(list) > 0 {
							msg = "无匹配的 Compose 配置"
						}
					}
					dlgEmpty(msg)
				}
			})
		})
	}
	return view, load
}
