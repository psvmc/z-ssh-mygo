package appui

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"sync/atomic"
)

type fileTask struct {
	name     string
	status   *ui.Signal[string]
	finished *ui.Signal[bool]
	stop     atomic.Bool
}

func (t *TerminalTab) startTask(a *App, name string, paths []string, run func(string) error) {
	task := &fileTask{name: name, status: ui.NewSignal("准备中"), finished: ui.NewSignal(false)}
	t.Tasks.Set(append([]*fileTask{task}, t.Tasks.Peek()...))
	t.TaskOpen.Set(true)
	go func() {
		done := 0
		var failures []string
		for i, path := range paths {
			if task.stop.Load() {
				break
			}
			a.schedule(func() { task.status.Set(fmt.Sprintf("%d / %d  %s", i+1, len(paths), path)) })
			if err := run(path); err != nil {
				failures = append(failures, path+"  "+err.Error())
			} else {
				done++
			}
		}
		a.schedule(func() {
			result := fmt.Sprintf("完成 %d / %d", done, len(paths))
			if task.stop.Load() {
				result = "已停止 · " + result
			}
			if len(failures) > 0 {
				result += "\n" + strings.Join(failures, "\n")
			}
			task.status.Set(result)
			task.finished.Set(true)
			t.refreshFiles(a)
		})
	}()
}
func (t *TerminalTab) taskDialog() {
	dialogFrame(t.TaskOpen, "任务进度", pctW(65), 65, func() {
		ui.Dynamic(func() {
			if len(t.Tasks.Get()) == 0 {
				dlgEmpty("暂无进行中的任务")
				return
			}
			for _, task := range t.Tasks.Get() {
				dlgToolbar(func() {
					ui.Text(task.name).Style(h2St)
					ui.Text(task.status).Style(s.Of(s.Grow(1), s.MinWidth(0), s.TextColor(colTextMuted)))
					if !task.finished.Get() {
						toolButton("停止后续任务", func() { task.stop.Store(true) })
					}
				})
			}
		})
	}, func() {
		dlgDefaultButton("清除已完成", func() {
			var keep []*fileTask
			for _, task := range t.Tasks.Peek() {
				if !task.finished.Peek() {
					keep = append(keep, task)
				}
			}
			t.Tasks.Set(keep)
		})
		dlgPrimaryButton("关闭", func() { t.TaskOpen.Set(false) })
	})
}

func (t *TerminalTab) fileMenu(a *App, f FileItem) func(*ui.Menu) {
	return func(m *ui.Menu) {
		item := func(label string, fn func()) *ui.MenuItem {
			return m.Item(label).OnClick(func() { t.Selected.Set(f.Key()); fn() })
		}
		if f.IsDir {
			item("进入", func() { t.Path.Set(f.Path); t.refreshFiles(a) })
		} else {
			item("编辑", func() { t.fileAction(a, "edit") })
		}
		item("复制路径", func() { ui.Current().WriteClipboard(f.Path) })
		item("创建副本", func() { t.fileAction(a, "copy") })
		item("重命名", func() { t.openFileDialog(a, "rename") })
		item("修改权限", func() { t.openFileDialog(a, "chmod") })
		item("创建软链接", func() { t.openFileDialog(a, "symlink") })
		m.Separator()
		item("压缩为 ZIP", func() { t.fileAction(a, "zip") })
		item("压缩为 tar.gz", func() { t.fileAction(a, "tar.gz") })
		if !f.IsDir {
			item("解压", func() { t.fileAction(a, "extract") })
		}
		item("下载", func() { t.fileAction(a, "download") })
		item("删除", func() { t.openFileDialog(a, "delete") }).Danger()
	}
}

func (t *TerminalTab) batchDialog(a *App, id string, panel ui.Element) {
	title := map[string]string{"file-batch-download": "批量下载", "file-batch-delete": "批量删除", "file-batch": "批量替换", "batch-replace": "批量替换", "file-migrate": "本地迁移", "cross-server-migrate": "跨服务器迁移"}[id]
	sid := t.SessionID
	source := ui.NewSignal(t.listedDir)
	dest := ui.NewSignal("")
	files := ui.NewSignalFunc(t.Files.Peek(), nil)
	checked := ui.NewSignalFunc(map[string]bool{}, nil)
	mode := ui.NewSignal("content")
	if id == "file-migrate" {
		mode.Set("copy")
	}
	search, repl := ui.NewSignal(""), ui.NewSignal("")
	other, direction := ui.NewSignal(""), ui.NewSignal("push")
	remotePath := ui.NewSignal("")
	q := func(path string) string {
		return withQuery("/api/ssh/"+path, map[string]string{"session_id": sid, "dir": source.Peek()})
	}
	load := func() {
		dir := source.Peek()
		go func() {
			var resp struct {
				Files []FileItem
				Path  string
			}
			err := a.Client.Get(withQuery("/api/ssh/files", map[string]string{"session_id": sid, "path": dir}), &resp)
			a.schedule(func() {
				if dir != source.Peek() {
					return
				}
				if err != nil {
					toastError(err)
					return
				}
				source.Set(resp.Path)
				files.Set(resp.Files)
				checked.Set(map[string]bool{})
			})
		}()
	}
	submit := func() {
		var paths []string
		for _, f := range files.Peek() {
			if checked.Peek()[f.Path] {
				paths = append(paths, f.Path)
			}
		}
		if id == "cross-server-migrate" && direction.Peek() == "pull" {
			paths = strings.Split(strings.TrimSpace(remotePath.Peek()), "\n")
		}
		if len(paths) == 0 || paths[0] == "" {
			toast("请至少选择一项")
			return
		}
		if sid == "" || sid != t.SessionID {
			toast("会话已断开")
			return
		}
		if id == "file-batch-download" {
			t.dialogOpen.Set("")
			t.startTask(a, "下载", paths, func(path string) error {
				return a.Client.Get(withQuery("/api/ssh/download", map[string]string{"session_id": sid, "path": path, "open_folder": "0"}), nil)
			})
			return
		}
		if id == "cross-server-migrate" {
			serverID, _ := strconv.ParseInt(other.Peek(), 10, 64)
			command, err := scpCommand(a.selectedServer(serverID), paths, dest.Peek(), direction.Peek() == "pull")
			if err != nil {
				toastError(err)
				return
			}
			confirmDialog(ui.NewSignal(true), title, command, "执行", func() {
				if t.SessionID == sid {
					t.dialogOpen.Set("")
					t.runCommand(command)
				}
			})
			return
		}
		body := map[string]any{"paths": paths}
		path := q("delete-batch")
		if id == "file-migrate" {
			if strings.TrimSpace(dest.Peek()) == "" {
				toast("请输入目标目录")
				return
			}
			path = q("migrate-batch")
			body["mode"] = mode.Peek()
			body["dest_dir"] = dest.Peek()
		}
		run := func() {
			go func() {
				var resp struct{ Message string }
				err := a.Client.Post(path, body, &resp)
				a.schedule(func() {
					t.refreshFiles(a)
					if err != nil {
						toastError(err)
						return
					}
					toast(resp.Message)
					t.dialogOpen.Set("")
				})
			}()
		}
		if title == "批量替换" {
			path = q("replace-batch")
			body["mode"] = mode.Peek()
			body["search"] = search.Peek()
			body["replace"] = repl.Peek()
			preview := q("replace-preview")
			go func() {
				var resp struct {
					Items []struct {
						Path, Before, After, Error string
						Changed                    bool
					}
				}
				if err := a.Client.Post(preview, body, &resp); err != nil {
					a.postError(err)
					return
				}
				var lines []string
				for _, v := range resp.Items {
					if v.Error != "" {
						lines = append(lines, v.Path+"  "+v.Error)
					} else if v.Changed {
						lines = append(lines, v.Path+"\n"+v.Before+"\n→ "+v.After)
					}
				}
				a.schedule(func() {
					if len(lines) == 0 {
						toast("没有匹配项")
						return
					}
					open := ui.NewSignal(true)
					dialogFrame(open, "替换预览", pctW(80), 80, func() { ui.Text(strings.Join(lines, "\n\n")).Style(subtleSt) }, func() {
						dlgDefaultButton("取消", func() { open.Set(false) })
						dlgPrimaryButton("执行替换", func() { open.Set(false); run() })
					})
				})
			}()
			return
		}
		confirmDialog(ui.NewSignal(true), title, fmt.Sprintf("确定%s以下 %d 项？\n%s", title, len(paths), strings.Join(paths[:min(5, len(paths))], "\n")), "确定", run)
	}
	toolDialogShell(panel, t, title, pctW(75), 86, func() {
		if id == "cross-server-migrate" {
			var ids, names []string
			for _, v := range a.Servers.Peek() {
				if v.ID != t.ServerID && v.Type == "ssh" {
					ids = append(ids, strconv.FormatInt(v.ID, 10))
					names = append(names, v.Name+" · "+v.Host)
				}
			}
			dlgToolbar(func() {
				dlgSelect(direction, []string{"push", "pull"}, []string{"推送", "拉取"}, 110)
				dlgSelect(other, ids, names, 250)
				for _, action := range []string{"check", "install"} {
					label := map[string]string{"check": "检测免密", "install": "同步公钥"}[action]
					toolButton(label, func() {
						serverID, _ := strconv.ParseInt(other.Peek(), 10, 64)
						if serverID == 0 {
							toast("请选择服务器")
							return
						}
						endpoint := q(action + "-cross-trust")
						do := func() {
							go func() {
								var resp struct{ Message string }
								if err := a.Client.Post(endpoint, map[string]int64{"target_server_id": serverID}, &resp); err != nil {
									a.postError(err)
									return
								}
								a.schedule(func() { toast(resp.Message) })
							}()
						}
						if action == "install" {
							confirmDialog(ui.NewSignal(true), label, "将当前服务器公钥安装到 "+a.currentServerName(serverID)+"？", "确定", do)
						} else {
							do()
						}
					})
				}
			})
		}
		ui.Show(func() bool { return direction.Get() == "pull" }, func() {
			ui.TextArea(remotePath).Placeholder("对端源文件绝对路径，每行一项").Style(s.Of(s.Width(s.Fill), s.Grow(1)))
		}, func() {
			dlgToolbar(func() {
				ui.TextInput(source).OnSubmit(load).Style(s.Grow(1))
				dlgDefaultButton("进入", load)
				dlgDefaultButton("全选", func() {
					all := map[string]bool{}
					for _, v := range files.Peek() {
						all[v.Path] = true
					}
					checked.Set(all)
				})
				dlgDefaultButton("取消全选", func() { checked.Set(map[string]bool{}) })
			})
			ui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))).Children(func() {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					ui.Dynamic(func() {
						sel := checked.Get()
						for _, v := range files.Get() {
							ui.Row().Style(s.Of(s.Height(32), s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
								mark := "☐"
								if sel[v.Path] {
									mark = "☑"
								}
								ui.Text(mark + "  " + v.Name).Style(s.Of(s.Grow(1), s.Cursor(s.CursorPointer))).OnClick(func() {
									next := map[string]bool{}
									for k, val := range sel {
										next[k] = val
									}
									next[v.Path] = !next[v.Path]
									checked.Set(next)
								})
								if v.IsDir {
									toolButton("进入", func() { source.Set(v.Path); load() })
								}
							})
						}
					})
				})
			})
		})
		if id == "file-migrate" {
			dlgSelect(mode, []string{"copy", "move"}, []string{"复制", "移动"}, 150)
		}
		if id == "file-migrate" || id == "cross-server-migrate" {
			field("目标目录", dest, "目标绝对路径")
		}
		if title == "批量替换" {
			dlgSelect(mode, []string{"content", "filename"}, []string{"替换内容", "替换文件名"}, 160)
			field("查找", search, "查找内容")
			field("替换为", repl, "替换内容")
		}
	}, func() {
		dlgDefaultButton("取消", func() { t.dialogOpen.Set("") })
		label := title
		if title == "批量替换" {
			label = "预览"
		}
		dlgPrimaryButton(label, submit)
	})
}

func scpCommand(other ServerItem, paths []string, dest string, pull bool) (string, error) {
	if other.Type != "ssh" || other.Host == "" || other.Port < 1 || strings.ContainsAny(other.Host+other.Username, "\x00\r\n \t@/") || strings.HasPrefix(other.Host, "-") {
		return "", fmt.Errorf("请选择有效的 SSH 服务器")
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("请选择文件")
	}
	quote := func(p string) string { return "'" + strings.ReplaceAll(p, "'", "'\\''") + "'" }
	host := other.Host
	if strings.Contains(host, ":") && !strings.HasPrefix(host, "[") {
		host = "[" + host + "]"
	}
	if other.Username != "" {
		host = other.Username + "@" + host
	}
	var args []string
	for i, p := range append(append([]string{}, paths...), dest) {
		if !strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\x00\r\n") {
			return "", fmt.Errorf("请输入有效绝对路径")
		}
		if pull == (i < len(paths)) {
			p = host + ":" + p
		}
		args = append(args, quote(p))
	}
	return fmt.Sprintf("scp -r -P %d -- %s", other.Port, strings.Join(args, " ")), nil
}
