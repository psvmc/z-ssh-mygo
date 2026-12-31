package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"path"
	"strings"
)

func nginxRows(servers []map[string]any, search string) []map[string]string {
	keys := []string{"config_file", "type", "server_names", "listen", "root", "proxy_target"}
	rows := appuiTable(servers, keys)
	query := strings.ToLower(strings.TrimSpace(search))
	if query == "" {
		return rows
	}
	out := rows[:0]
	for _, row := range rows {
		for _, key := range keys {
			if strings.Contains(strings.ToLower(row[key]), query) {
				out = append(out, row)
				break
			}
		}
	}
	return out
}

func nginxConfigs(app *App, sid, root string, certs []map[string]any, load func()) {
	type item struct{ cert, domain, expires, file string }
	var rows []item
	for _, c := range certs {
		expires := MapString(c, "expire_at")
		if MapString(c, "expired") == "true" {
			expires = "已过期 " + expires
		}
		if msg := MapString(c, "error"); msg != "" {
			expires = msg
		}
		var domains, files []string
		for key, dest := range map[string]*[]string{"domains": &domains, "configs": &files} {
			switch v := c[key].(type) {
			case []string:
				*dest = v
			case []any:
				for _, s := range v {
					if str, ok := s.(string); ok {
						*dest = append(*dest, str)
					}
				}
			}
		}
		if len(files) == 0 {
			files = []string{""}
		}
		for _, file := range files {
			rows = append(rows, item{MapString(c, "name"), strings.Join(domains, ", "), expires, file})
		}
	}
	if len(rows) == 0 {
		dlgEmpty("暂无证书配置")
		return
	}
	rename := ui.NewSignal(false)
	name := ui.NewSignal("")
	var selected string
	run := func(action, file, newName string) {
		url := withQuery("/api/ssh/"+action, map[string]string{"session_id": sid, "path": file, "name": newName})
		var body any
		if action == "backup" {
			url = "/api/ssh/nginx-certs/backup"
			body = map[string]string{"session_id": sid, "path": file, "root": root}
		}
		go func() {
			var resp map[string]any
			if err := app.Client.Post(url, body, &resp); err != nil {
				app.postError(err)
				return
			}
			app.schedule(func() {
				switch action {
				case "edit":
					toast("已在本地编辑器打开")
					return
				case "backup":
					toast("已移至 " + MapString(resp, "path"))
				case "rename":
					rename.Set(false)
					toast("已重命名")
				}
				load()
			})
		}()
	}
	modalDialog(rename, "重命名", 440, func() { ui.TextInput(name).Style(s.Width(s.Fill)) }, func() {
		dlgDefaultButton("取消", func() { rename.Set(false) })
		dlgPrimaryButton("确定", func() {
			n := strings.TrimSpace(name.Peek())
			if n == "" || n == "." || n == ".." || strings.ContainsAny(n, "/\\") {
				toast("请输入有效文件名")
				return
			}
			run("rename", selected, n)
		})
	})
	dialogTable(rows, func(r item) string { return r.cert + "\x00" + r.file }, []ui.TableColumn{{Title: "证书名", Width: 150}, {Title: "域名", MinWidth: 100}, {Title: "到期时间", Width: 156}, {Title: "配置文件", MinWidth: 150}, {Title: "操作", Width: 220}}, func(r item, col int) {
		if col < 4 {
			ui.Text([]string{r.cert, r.domain, r.expires, strings.TrimPrefix(r.file, strings.TrimRight(root, "/")+"/")}[col]).Style(s.Of(s.TextColor(colText), s.FontSize(12), s.SingleLine(true)))
			return
		}
		if r.file == "" {
			return
		}
		ui.Row().Style(s.Gap(4)).Children(func() {
			listButton("编辑", btnInfo, func() { run("edit", r.file, "") })
			if strings.Contains(r.file, "/_bak/") {
				return
			}
			listButton("重命名", btnInfo, func() { selected = r.file; name.Set(path.Base(selected)); rename.Set(true) })
			listButton("移至备份", btnWarning, func() {
				confirmDialog(ui.NewSignal(true), "移至备份", "将 "+r.file+" 移至 _bak 目录？", "移至备份", func() { run("backup", r.file, "") })
			})
		})
	}).Label("证书列表")
}
