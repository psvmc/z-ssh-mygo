package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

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
	boundedDialog(open, "日志", 1060, 680, func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
			ui.Text(v.Name + " · 最近 500 行").Style(s.Of(subtleSt, s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
			dlgDefaultButton("刷新", load)
			dlgDefaultButton("复制日志", func() { ui.Current().WriteClipboard(logs.Peek()); toast("已复制") })
		})
		ui.TextArea(logs).ReadOnly(true).Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Font("Consolas, monospace"), s.FontSize(13)))
		openLoad(load)
	}, nil)
}

func largestFiles(a *App, sid, path string) {
	open := ui.NewSignal(true)
	rows := ui.NewSignalFunc([]terminal.DirUsageEntry{}, nil)
	boundedDialog(open, "最大文件", 860, 560, func() {
		ui.Text(path).Style(subtleSt, s.Width(s.Fill), s.SingleLine(true)).Tooltip(path)
		dialogTable(rows, func(v terminal.DirUsageEntry) string { return v.Path }, []ui.TableColumn{{Title: "文件路径", MinWidth: 220}, {Title: "占用", Width: 120}, {Title: "操作", Width: 80}}, func(v terminal.DirUsageEntry, col int) {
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
