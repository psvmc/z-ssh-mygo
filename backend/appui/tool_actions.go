package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"path"
	"strconv"
	"strings"
	"z-ssh-mygo/backend/internal/terminal"
)

func userForm(title, username string, act func(string, map[string]any)) {
	open := ui.NewSignal(true)
	name, password := ui.NewSignal(username), ui.NewSignal("")
	shell, home, groups := ui.NewSignal("/bin/bash"), ui.NewSignal(""), ui.NewSignal("")
	createHome := ui.NewSignal(true)
	repeat := ui.NewSignal("")
	heading := title
	if username != "" {
		heading = "改密"
	}
	modalDialog(open, heading, 490, func() {
		if username == "" {
			field("名称", name, "")
		} else {
			ui.Text(username).Style(h2St)
		}
		if title != "添加用户组" {
			formRow("密码", func() { ui.TextInput(password).Password(true).Style(inputSt) })
			formRow("确认密码", func() { ui.TextInput(repeat).Password(true).Style(inputSt) })
		}
		if title == "添加用户" {
			field("登录 Shell", shell, "/bin/bash")
			field("主目录", home, "默认主目录")
			field("附加组", groups, "多个组用逗号分隔")
			ui.Checkbox(createHome, "创建主目录")
		}
	}, func() {
		dlgDefaultButton("取消", func() { open.Set(false) })
		dlgPrimaryButton("确定", func() {
			n := strings.TrimSpace(name.Peek())
			if n == "" {
				toast("请输入名称")
				return
			}
			if password.Peek() != repeat.Peek() {
				toast("两次输入的密码不一致")
				return
			}
			switch title {
			case "添加用户组":
				act("/api/ssh/users/group-add", map[string]any{"name": n})
			case "添加用户":
				act("/api/ssh/users/add", map[string]any{"username": n, "password": password.Peek(), "shell": shell.Peek(), "home": home.Peek(), "groups": groups.Peek(), "create_home": createHome.Peek()})
			case "修改密码":
				if password.Peek() == "" {
					toast("请输入新密码")
					return
				}
				act("/api/ssh/users/update", map[string]any{"username": n, "action": "set_password", "value": password.Peek()})
			}
			password.Set("")
			repeat.Set("")
			open.Set(false)
		})
	})
}

func dockerLogs(a *App, sid string, v dockerService) {
	open := ui.NewSignal(true)
	logs := ui.NewSignal("")
	load := func() {
		go func() {
			var resp struct{ Logs string }
			err := a.Client.Post("/api/ssh/docker/logs", map[string]any{"session_id": sid, "kind": v.Kind, "id": v.ID, "tail": 500}, &resp)
			if err != nil {
				a.postError(err)
				return
			}
			a.schedule(func() { logs.Set(resp.Logs) })
		}()
	}
	dialogFrame(open, "日志", pctW(96), 92, func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
			ui.Text(v.Name + " · 最近 500 行").Style(s.Of(subtleSt, s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
			dlgDefaultButton("刷新", load)
			dlgDefaultButton("复制日志", func() { ui.Current().WriteClipboard(logs.Peek()); toast("已复制") })
		})
		ui.TextArea(logs).Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Font("Consolas, monospace"), s.FontSize(13)))
		openLoad(load)
	}, nil)
}

func largestFiles(a *App, sid, path string) {
	open := ui.NewSignal(true)
	rows := ui.NewSignalFunc([]terminal.DirUsageEntry{}, nil)
	dialogFrame(open, "最大文件", pctW(96), 92, func() {
		ui.Text(path).Style(subtleSt)
		ui.Table(rows, func(v terminal.DirUsageEntry) string { return v.Path }, []ui.TableColumn{{Title: "文件路径", MinWidth: 220}, {Title: "占用", Width: 120}, {Title: "操作", Width: 80}}, func(v terminal.DirUsageEntry, col int) {
			switch col {
			case 0:
				ui.Text(v.Path).Style(s.SingleLine(true)).Tooltip(v.Path)
			case 1:
				ui.Text(v.Size)
			case 2:
				copyChip(a, v.Path)
			}
		}).Label("最大文件列表")
	}, nil)
	go func() {
		var resp struct{ Data []terminal.DirUsageEntry }
		if err := a.Client.Get(withQuery("/api/ssh/dir-largest-files", map[string]string{"session_id": sid, "path": path, "limit": "20"}), &resp); err != nil {
			a.postError(err)
			return
		}
		a.schedule(func() { rows.Set(resp.Data) })
	}()
}

func editAccount(v userInfo, kind string, act func(string, map[string]any)) {
	open := ui.NewSignal(true)
	value := ui.NewSignal(v.Shell)
	remove := ui.NewSignal(false)
	if kind == "所属组" {
		value.Set(strings.Join(v.Groups, ","))
	}
	modalDialog(open, map[string]string{"登录 Shell": "Shell", "所属组": "组", "删除用户": "删除"}[kind], 480, func() {
		ui.Text(v.Name).Style(h2St)
		switch kind {
		case "删除用户":
			ui.Text("确定删除用户 " + v.Name + "？").Style(labelSt)
			ui.Checkbox(remove, "同时删除主目录及邮件池（userdel -r）")
		case "所属组":
			field("附加组", value, "多个组用逗号分隔")
			ui.Text("保存后将替换现有附加组。").Style(subtleSt)
		default:
			field("登录 Shell", value, "如 /bin/bash")
		}
	}, func() {
		dlgDefaultButton("取消", func() { open.Set(false) })
		if kind == "删除用户" {
			dlgDangerButton("删除", func() {
				act("/api/ssh/users/delete", map[string]any{"username": v.Name, "remove_home": remove.Peek()})
				open.Set(false)
			})
			return
		}
		dlgPrimaryButton("确定", func() {
			op := "set_shell"
			if kind == "所属组" {
				op = "set_groups"
			}
			act("/api/ssh/users/update", map[string]any{"username": v.Name, "action": op, "value": strings.TrimSpace(value.Peek())})
			open.Set(false)
		})
	})
}
func memoryActions(current int, act func(string, map[string]any, string)) {
	actionMenu("清理缓存", btnRegular, func(m *ui.Menu) {
		for i, label := range []string{"仅清理页缓存 (1)", "清理目录项和 inode (2)", "清理全部缓存 (3)"} {
			m.Item(label).OnClick(func() {
				confirmDialog(ui.NewSignal(true), label, "确定执行"+label+"？", "确定", func() { act("/api/ssh/memory/drop-caches", map[string]any{"level": i + 1}, "缓存已释放") })
			})
		}
	})
	actionMenu("Swap 操作", btnRegular, func(m *ui.Menu) {
		for i, label := range []string{"开启全部 Swap (swapon -a)", "关闭全部 Swap (swapoff -a)"} {
			m.Item(label).OnClick(func() {
				confirmDialog(ui.NewSignal(true), label, label+"？请确认可用内存充足。", "确定", func() {
					act("/api/ssh/memory/swap", map[string]any{"action": []string{"swapon", "swapoff"}[i]}, "Swap 设置已更新")
				})
			})
		}
		m.Item("设置 vm.swappiness").OnClick(func() {
			open := ui.NewSignal(true)
			value := ui.NewSignal(strconv.Itoa(current))
			modalDialog(open, "设置 vm.swappiness", 420, func() { field("swappiness", value, "0–200") }, func() {
				dlgDefaultButton("取消", func() { open.Set(false) })
				dlgPrimaryButton("确定", func() {
					n, err := strconv.Atoi(value.Peek())
					if err != nil || n < 0 || n > 200 {
						toast("请输入 0 至 200 的整数")
						return
					}
					act("/api/ssh/memory/swap", map[string]any{"action": "swappiness", "swappiness": n}, "swappiness 已更新")
					open.Set(false)
				})
			})
		})
	})
}

func logBrowser(a *App, sid string, selected *ui.Signal[string]) {
	dir := ui.NewSignal("/")
	files := ui.NewSignalFunc([]FileItem{}, nil)
	status := ui.NewSignal("")
	current := "/"
	var seq int
	load := func(p string) {
		seq++
		request := seq
		status.Set("加载中…")
		go func() {
			var res struct {
				Path  string
				Files []FileItem
			}
			err := a.Client.Get(withQuery("/api/ssh/files", map[string]string{"session_id": sid, "path": p}), &res)
			a.schedule(func() {
				if request != seq {
					return
				}
				if err != nil {
					status.Set(err.Error())
					return
				}
				current = res.Path
				dir.Set(current)
				selected.Set("")
				files.Set(res.Files)
				status.Set("")
			})
		}()
	}
	enter := func() { load(dir.Peek()) }
	dlgToolbar(func() {
		ui.TextInput(dir).Placeholder("输入目录路径").OnSubmit(enter).Style(s.Grow(1))
		dlgPrimaryButton("进入", enter)
		dlgDefaultButton("上级", func() { load(path.Dir(current)) })
	})
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Height(150), s.Radius(8), s.Background(colSidebar))).Children(func() {
		ui.Dynamic(func() {
			if status.Get() != "" {
				ui.Text(status).Style(subtleSt)
				return
			}
			for _, v := range files.Get() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(6, 10), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
					if selected.Get() == v.Path {
						return s.Background(colAccentSoft)
					}
					return s.Background(s.Transparent)
				}))).OnClick(func() {
					if v.IsDir {
						load(v.Path)
					} else {
						selected.Set(v.Path)
					}
				}).Children(func() {
					if v.IsDir {
						icon("folder", 15, colAccent)
					} else {
						icon("file", 15, colTextMuted)
					}
					ui.Text(v.Name).Style(labelSt)
					ui.Spacer()
					if !v.IsDir {
						ui.Text(formatSize(v.Size)).Style(subtleSt)
					}
					ui.Text(v.ModTime).Style(subtleSt)
				})
			}
		})
	})
	ui.TextInput(selected).Placeholder("选择日志文件或输入文件路径").Style(s.Width(s.Fill))
	openLoad(enter)
}
