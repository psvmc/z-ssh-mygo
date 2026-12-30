package appui

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toolField 工具对话框输入项。
type toolField struct {
	Key         string
	Label       string
	Default     string
	Placeholder string
}

// toolAction 工具操作按钮：调用指定 API。
type toolAction struct {
	Label   string
	Method  string
	Path    string
	Body    map[string]any
	Confirm string
}

// toolSpec 声明式工具定义：覆盖后端全部 /api/ssh 运维接口。
type toolSpec struct {
	ID      string
	Title   string
	Group   string
	Query   string
	Method  string
	QBody   map[string]any
	Fields  []toolField
	Actions []toolAction
	RawKeys []string
}

var toolSpecs = []toolSpec{
	// 服务与容器（参考 ToolsDrawer 分组）
	{ID: "service-list", Title: "服务管理", Group: "服务与容器", Query: "/api/ssh/service-list?session_id={sid}",
		Fields: []toolField{{Key: "name", Label: "服务名称"}, {Key: "action", Label: "动作 (start/stop/restart)", Default: "restart"}},
		Actions: []toolAction{{Label: "执行", Method: "POST", Path: "/api/ssh/service/action",
			Body: map[string]any{"session_id": "{sid}", "name": "{name}", "action": "{action}"}}},
	},
	{ID: "crontab", Title: "定时任务", Group: "服务与容器", Query: "/api/ssh/crontab-list", Method: "POST", QBody: map[string]any{"session_id": "{sid}"},
		Fields: []toolField{{Key: "schedule", Label: "cron 表达式", Placeholder: "*/5 * * * *"}, {Key: "command", Label: "命令"}, {Key: "line_number", Label: "行号"}},
		Actions: []toolAction{
			{Label: "添加任务", Method: "POST", Path: "/api/ssh/crontab-add", Body: map[string]any{"session_id": "{sid}", "schedule": "{schedule}", "command": "{command}"}},
			{Label: "删除任务", Method: "POST", Path: "/api/ssh/crontab-delete", Body: map[string]any{"session_id": "{sid}", "line_number": "{line_number}"}},
		},
	},
	{ID: "docker", Title: "Docker管理", Group: "服务与容器", Query: "/api/ssh/docker?session_id={sid}",
		Fields: []toolField{{Key: "id", Label: "容器/镜像 ID"}, {Key: "kind", Label: "类型", Default: "container"},
			{Key: "action", Label: "动作", Default: "restart"}},
		Actions: []toolAction{
			{Label: "容器操作", Method: "POST", Path: "/api/ssh/docker/action", Body: map[string]any{
				"session_id": "{sid}", "id": "{id}", "kind": "{kind}", "action": "{action}"}},
			{Label: "删除镜像", Method: "POST", Path: "/api/ssh/docker/image/delete", Body: map[string]any{"session_id": "{sid}", "id": "{id}"}},
			{Label: "清理无用镜像", Method: "POST", Path: "/api/ssh/docker/prune", Body: map[string]any{"session_id": "{sid}", "unused_tags": true, "build_cache": true}},
			{Label: "查看日志", Method: "POST", Path: "/api/ssh/docker/logs", Body: map[string]any{"session_id": "{sid}", "id": "{id}", "kind": "{kind}", "tail": 500}},
		},
		RawKeys: []string{"logs"},
	},
	{ID: "nginx-manage", Title: "Nginx管理", Group: "服务与容器",
		Fields: []toolField{{Key: "root", Label: "配置目录", Default: "/etc/nginx/conf.d"}, {Key: "session_id", Label: "会话", Default: "{sid}"}},
		Actions: []toolAction{
			{Label: "证书管理", Method: "GET", Path: "/api/ssh/nginx-certs?session_id={sid}&root={root}"},
			{Label: "站点管理", Method: "GET", Path: "/api/ssh/nginx-servers?session_id={sid}&root={root}"},
			{Label: "检查配置", Method: "POST", Path: "/api/ssh/nginx-certs/test", Body: map[string]any{"session_id": "{sid}"}},
			{Label: "重载 Nginx", Method: "POST", Path: "/api/ssh/nginx-certs/restart", Body: map[string]any{"session_id": "{sid}"}},
		},
		RawKeys: []string{"output"},
	},
	// 网络
	{ID: "ip-list", Title: "IP 地址", Group: "网络", Query: "/api/ssh/ip-list?session_id={sid}"},
	{ID: "port-query", Title: "端口查询", Group: "网络", Query: "/api/ssh/port-list?session_id={sid}"},
	{ID: "network-diag", Title: "网络诊断", Group: "网络",
		Fields: []toolField{{Key: "action", Label: "动作 (ping/dns/http/routes)", Default: "ping"}, {Key: "target", Label: "目标", Placeholder: "8.8.8.8"}, {Key: "url", Label: "URL"}},
		Actions: []toolAction{{Label: "执行诊断", Method: "POST", Path: "/api/ssh/net-diag",
			Body: map[string]any{"session_id": "{sid}", "action": "{action}", "target": "{target}", "url": "{url}"}}},
		RawKeys: []string{"output"},
	},
	{ID: "firewall", Title: "防火墙", Group: "网络", Query: "/api/ssh/iptables-list",
		Method: "POST", QBody: map[string]any{"session_id": "{sid}", "table": "{table}"},
		Fields: []toolField{
			{Key: "table", Label: "表", Default: "filter"}, {Key: "chain", Label: "链", Default: "INPUT"},
			{Key: "target", Label: "目标", Default: "ACCEPT"}, {Key: "protocol", Label: "协议", Default: "tcp"},
			{Key: "source", Label: "来源"}, {Key: "port", Label: "端口"}, {Key: "rule_num", Label: "规则编号"},
		},
		Actions: []toolAction{
			{Label: "添加规则", Method: "POST", Path: "/api/ssh/iptables-add",
				Body: map[string]any{"session_id": "{sid}", "table": "{table}", "chain": "{chain}", "target": "{target}",
					"protocol": "{protocol}", "source": "{source}", "port": "{port}"}},
			{Label: "删除规则", Method: "POST", Path: "/api/ssh/iptables-delete",
				Body: map[string]any{"session_id": "{sid}", "table": "{table}", "chain": "{chain}", "rule_num": "{rule_num}"}},
		},
	},
	// 系统监控
	{ID: "system-info", Title: "系统信息", Group: "系统监控", Query: "/api/ssh/sysinfo?session_id={sid}"},
	{ID: "monitor", Title: "资源监控", Group: "系统监控", Query: "/api/ssh/monitor?session_id={sid}"},
	{ID: "memory-diagnose", Title: "内存与OOM排查", Group: "系统监控", Query: "/api/ssh/memory/diagnose",
		Method: "POST", QBody: map[string]any{"session_id": "{sid}"},
		Fields: []toolField{{Key: "level", Label: "清理级别 (1-3)", Default: "1"}, {Key: "swappiness", Label: "swappiness", Default: "10"}},
		Actions: []toolAction{
			{Label: "释放缓存", Method: "POST", Path: "/api/ssh/memory/drop-caches", Body: map[string]any{"session_id": "{sid}", "level": "{level}"}},
			{Label: "设置 swappiness", Method: "POST", Path: "/api/ssh/memory/swap", Body: map[string]any{"session_id": "{sid}", "action": "swappiness", "swappiness": "{swappiness}"}},
		},
	},
	{ID: "process-manage", Title: "进程管理", Group: "系统监控", Query: "/api/ssh/process-list?session_id={sid}&sort=cpu&limit=150",
		Fields: []toolField{{Key: "pid", Label: "PID"}, {Key: "signal", Label: "信号", Default: "TERM"}},
		Actions: []toolAction{{Label: "结束进程", Method: "POST", Path: "/api/ssh/process/kill",
			Body: map[string]any{"session_id": "{sid}", "pid": "{pid}", "signal": "{signal}"}, Confirm: "确定结束该进程？"}},
	},
	{ID: "shell-job-manage", Title: "任务管理", Group: "系统监控", Query: "/api/ssh/shell-jobs?session_id={sid}&auto_suspend=1",
		Fields: []toolField{{Key: "job_num", Label: "作业号"}, {Key: "action", Label: "动作", Default: "fg"}},
		Actions: []toolAction{{Label: "执行", Method: "POST", Path: "/api/ssh/shell-jobs/action",
			Body: map[string]any{"session_id": "{sid}", "action": "{action}", "job_num": "{job_num}"}}},
	},
	// 主机管理
	{ID: "user-manage", Title: "用户管理", Group: "主机管理", Query: "/api/ssh/users/list", Method: "POST", QBody: map[string]any{"session_id": "{sid}"},
		Fields: []toolField{
			{Key: "username", Label: "用户名"}, {Key: "password", Label: "密码"},
			{Key: "shell", Label: "Shell", Default: "/bin/bash"}, {Key: "action", Label: "操作", Default: "lock"},
			{Key: "name", Label: "用户组名"},
		},
		Actions: []toolAction{
			{Label: "添加用户", Method: "POST", Path: "/api/ssh/users/add", Body: map[string]any{
				"session_id": "{sid}", "username": "{username}", "password": "{password}", "shell": "{shell}", "create_home": true}},
			{Label: "修改用户", Method: "POST", Path: "/api/ssh/users/update", Body: map[string]any{
				"session_id": "{sid}", "username": "{username}", "action": "{action}", "value": "{password}"}},
			{Label: "删除用户", Method: "POST", Path: "/api/ssh/users/delete", Body: map[string]any{
				"session_id": "{sid}", "username": "{username}", "remove_home": false}, Confirm: "确定删除用户？"},
			{Label: "添加用户组", Method: "POST", Path: "/api/ssh/users/group-add", Body: map[string]any{"session_id": "{sid}", "name": "{name}"}},
			{Label: "删除用户组", Method: "POST", Path: "/api/ssh/users/group-delete", Body: map[string]any{"session_id": "{sid}", "name": "{name}"}},
		},
	},
	{ID: "time-sync", Title: "时间与NTP", Group: "主机管理", Query: "/api/ssh/time/info",
		Method: "POST", QBody: map[string]any{"session_id": "{sid}"},
		Fields: []toolField{
			{Key: "timezone", Label: "时区", Placeholder: "Asia/Shanghai"},
			{Key: "server", Label: "NTP 服务器", Placeholder: "pool.ntp.org"},
			{Key: "date_time", Label: "日期时间", Placeholder: "2026-01-01 12:00:00"},
		},
		Actions: []toolAction{
			{Label: "立即同步", Method: "POST", Path: "/api/ssh/time/sync", Body: map[string]any{"session_id": "{sid}"}},
			{Label: "设置时区", Method: "POST", Path: "/api/ssh/time/set-timezone", Body: map[string]any{"session_id": "{sid}", "timezone": "{timezone}"}},
			{Label: "启用 NTP", Method: "POST", Path: "/api/ssh/time/set-ntp", Body: map[string]any{"session_id": "{sid}", "enabled": true}},
			{Label: "停用 NTP", Method: "POST", Path: "/api/ssh/time/set-ntp", Body: map[string]any{"session_id": "{sid}", "enabled": false}},
			{Label: "配置 NTP 服务", Method: "POST", Path: "/api/ssh/time/setup-ntp", Body: map[string]any{"session_id": "{sid}", "server": "{server}"}},
			{Label: "设置系统时间", Method: "POST", Path: "/api/ssh/time/set-datetime", Body: map[string]any{"session_id": "{sid}", "date_time": "{date_time}"}},
		},
	},
	{ID: "disk-manage", Title: "磁盘管理", Group: "主机管理", Query: "/api/ssh/disk-partition/tree?session_id={sid}",
		Fields: []toolField{{Key: "action", Label: "操作", Default: "grow_partition"}, {Key: "device", Label: "设备"}, {Key: "mount_point", Label: "挂载点"}},
		Actions: []toolAction{{Label: "执行分区操作", Method: "POST", Path: "/api/ssh/disk-partition/action",
			Body: map[string]any{"session_id": "{sid}", "action": "{action}", "device": "{device}", "mount_point": "{mount_point}"}, Confirm: "磁盘分区操作具有风险，确定继续？"}},
	},
	{ID: "disk-partition", Title: "磁盘分区", Group: "主机管理", Query: "/api/ssh/disk-list?session_id={sid}",
		Fields: []toolField{{Key: "action", Label: "操作", Default: "create_partition"}, {Key: "device", Label: "设备"}, {Key: "fs_type", Label: "文件系统", Default: "ext4"}, {Key: "mount_point", Label: "挂载点"}},
		Actions: []toolAction{{Label: "执行", Method: "POST", Path: "/api/ssh/disk-partition/action",
			Body: map[string]any{"session_id": "{sid}", "action": "{action}", "device": "{device}", "fs_type": "{fs_type}", "mount_point": "{mount_point}"}, Confirm: "磁盘分区操作具有风险，确定继续？"}},
	},
	{ID: "dir-usage", Title: "目录占用", Group: "主机管理",
		Fields:  []toolField{{Key: "path", Label: "目录", Default: "/"}},
		Actions: []toolAction{{Label: "分析", Method: "GET", Path: "/api/ssh/dir-usage"}},
	},
	// 日志与记录
	{ID: "journal-log", Title: "系统日志", Group: "日志与记录", Query: "/api/ssh/journal?session_id={sid}&lines=200",
		Fields:  []toolField{{Key: "unit", Label: "Unit"}, {Key: "priority", Label: "级别"}, {Key: "since", Label: "起始时间"}},
		Actions: []toolAction{{Label: "查询日志", Method: "GET", Path: "/api/ssh/journal"}},
		RawKeys: []string{"lines"},
	},
	{ID: "log-analysis", Title: "项目日志", Group: "日志与记录",
		Fields: []toolField{{Key: "path", Label: "日志文件"}, {Key: "lines", Label: "行数", Default: "200"}},
		Actions: []toolAction{{Label: "分析", Method: "POST", Path: "/api/ssh/log/analyze",
			Body: map[string]any{"session_id": "{sid}", "path": "{path}", "lines": "{lines}"}}},
	},
	{ID: "command-history", Title: "历史命令", Group: "日志与记录", Query: "/api/ssh/command-history?session_id={sid}",
		Actions: []toolAction{{Label: "在终端重放所选命令", Method: "NONE"}}},
	// 文件工具
	{ID: "file-migrate", Title: "本地迁移", Group: "文件工具",
		Fields:  []toolField{{Key: "src", Label: "源路径"}, {Key: "dst", Label: "目标目录"}},
		Actions: []toolAction{{Label: "迁移", Method: "POST", Path: "/api/ssh/copy", Body: map[string]any{"session_id": "{sid}", "path": "{src}"}}},
	},
	{ID: "cross-server-migrate", Title: "跨服务器迁移", Group: "文件工具",
		Fields:  []toolField{{Key: "target_session", Label: "目标会话 ID"}, {Key: "path", Label: "路径"}},
		Actions: []toolAction{{Label: "开始迁移", Method: "POST", Path: "/api/ssh/migrate-batch", Body: map[string]any{"session_id": "{sid}", "target_session": "{target_session}", "paths": []string{"{path}"}}}},
	},
	{ID: "batch-replace", Title: "批量替换", Group: "文件工具",
		Fields: []toolField{{Key: "dir", Label: "目录", Default: "/"}, {Key: "search", Label: "查找"}, {Key: "replace", Label: "替换"}},
		Actions: []toolAction{{Label: "预览", Method: "POST", Path: "/api/ssh/replace-preview", Body: map[string]any{"session_id": "{sid}"}},
			{Label: "执行替换", Method: "POST", Path: "/api/ssh/replace-batch", Body: map[string]any{"session_id": "{sid}", "dir": "{dir}"}}},
	},
}

func toolByID(id string) *toolSpec {
	for i := range toolSpecs {
		if toolSpecs[i].ID == id {
			return &toolSpecs[i]
		}
	}
	return nil
}

// registerTerminalDialogs 注册工具抽屉与各工具的独立对话框。
func registerTerminalDialogs(app *App, t *TerminalTab) {
	toolDrawer(app, t)
	dialogForWithClose(t.dialogOpen, func(id string, panel ui.Element) {
		switch id {
		case "file-migrate":
			fileMigrateDialog(app, t, panel)
			return
		case "cross-server-migrate":
			crossMigrateDialog(app, t, panel)
			return
		case "batch-replace":
			batchReplaceDialog(app, t, panel)
			return
		}
		if strings.HasPrefix(id, "file-batch") {
			t.batchDialog(app, id, panel)
			return
		}
		if strings.HasPrefix(id, "file-") {
			t.renderFileDialog(app, id, panel)
			return
		}
		spec := toolByID(id)
		if spec == nil {
			return
		}
		renderToolDialog(app, t, spec, panel)
	})
}

// toolDialogBody 通用工具对话框：表单 + 动作 + 自动识别的数据表格/原始输出。
func toolDialogBody(app *App, t *TerminalTab, spec *toolSpec) {
	vals := map[string]*ui.Signal[string]{}
	for _, f := range spec.Fields {
		vals[f.Key] = ui.NewSignal(f.Default)
	}
	selected := ui.NewSignal("")
	tableData := ui.NewSignalFunc([]map[string]string{}, nil)
	rawText := ui.NewSignal("")
	status := ui.NewSignal("")

	render := func() {
		path, body := expandSpec(spec, t, vals)
		var resp map[string]any
		method := spec.Method
		if method == "" {
			method = "GET"
		}
		var err error
		if method == "POST" {
			err = app.Client.Post(path, body, &resp)
		} else {
			err = app.Client.Get(path, &resp)
		}
		if err != nil {
			app.schedule(func() { status.Set("错误：" + err.Error()) })
			return
		}
		rows := extractRows(resp)
		raw := extractRaw(resp, spec.RawKeys)
		app.schedule(func() {
			status.Set("")
			tableData.Set(rows)
			rawText.Set(raw)
		})
	}

	if spec.Query != "" {
		go render()
	}

	if len(spec.Fields) > 0 {
		ui.Row().Style(s.Of(s.Gap(8), s.Wrap(true))).Children(func() {
			for _, f := range spec.Fields {
				field(f.Label, vals[f.Key], f.Placeholder)
			}
		})
	}
	if len(spec.Actions) > 0 {
		ui.Row().Style(s.Of(s.Gap(8), s.Wrap(true))).Children(func() {
			for _, act := range spec.Actions {
				a := act
				toolButton(a.Label, func() {
					if a.Method == "NONE" {
						if spec.ID == "command-history" {
							if cmd := cellOf(selected.Peek(), "command"); cmd != "" {
								t.runCommand(cmd)
								t.dialogOpen.Set("")
							}
						}
						return
					}
					if a.Confirm != "" {
						ok := ui.NewSignal(true)
						confirmDialog(ok, a.Label, a.Confirm, "确定", func() { execToolAction(app, t, a, vals, render) })
						return
					}
					execToolAction(app, t, a, vals, render)
				})
			}
		})
	}
	ui.Text(status).Style(s.Of(s.FontSize(12), s.TextColor(colDangerText)))

	cols := []ui.TableColumn{{Title: "结果", Width: 0, MinWidth: 120}}
	ui.Table(tableData, func(m map[string]string) string {
		if v, ok := m["__key"]; ok {
			return v
		}
		b, _ := json.Marshal(m)
		return string(b)
	}, cols, func(m map[string]string, col int) {
		ui.Text(m["__summary"]).Style(s.SingleLine(true))
	}).Select(selected).OnActivate(func(m map[string]string) {
		selected.Set(m["__key"])
	}).RowLabel(func(m map[string]string) string { return m["__summary"] }).Label(spec.Title)

	ui.Show(func() bool { return rawText.Get() != "" }, func() {
		ui.TextArea(rawText).ReadOnly(true).Style(s.Of(s.Width(s.Fill), s.MinHeight(140), s.MaxHeight(280)))
	})
}

func execToolAction(app *App, t *TerminalTab, a toolAction, vals map[string]*ui.Signal[string], after func()) {
	path, body := expandAction(a, t, vals)
	method := a.Method
	if method == "" {
		method = "POST"
	}
	go func() {
		var resp map[string]any
		var err error
		if method == "GET" {
			err = app.Client.Get(path, &resp)
		} else {
			err = app.Client.Post(path, body, &resp)
		}
		if err != nil {
			app.postError(err)
			return
		}
		if msg := MapString(resp, "message"); msg != "" {
			app.schedule(func() { toast(msg) })
		}
		after()
	}()
}

func expandSpec(spec *toolSpec, t *TerminalTab, vals map[string]*ui.Signal[string]) (string, map[string]any) {
	q := map[string]string{}
	for k, v := range vals {
		q[k] = v.Peek()
	}
	path := substitute(spec.Query, t, q)
	body := map[string]any{}
	for k, v := range spec.QBody {
		body[k] = substituteAny(v, t, q)
	}
	return path, body
}

func expandAction(a toolAction, t *TerminalTab, vals map[string]*ui.Signal[string]) (string, map[string]any) {
	q := map[string]string{}
	for k, v := range vals {
		q[k] = v.Peek()
	}
	path := substitute(a.Path, t, q)
	body := map[string]any{}
	for k, v := range a.Body {
		body[k] = substituteAny(v, t, q)
	}
	return path, body
}

func substitute(raw string, t *TerminalTab, vals map[string]string) string {
	out := strings.ReplaceAll(raw, "{sid}", t.SessionID)
	for k, v := range vals {
		out = strings.ReplaceAll(out, "{"+k+"}", v)
	}
	return out
}

func substituteAny(v any, t *TerminalTab, vals map[string]string) any {
	switch x := v.(type) {
	case string:
		return substitute(x, t, vals)
	default:
		return v
	}
}

func cellOf(key, field string) string {
	for _, part := range strings.Split(key, "\n") {
		if strings.HasPrefix(part, field+"=") {
			return strings.TrimPrefix(part, field+"=")
		}
	}
	return ""
}

// extractRows 从任意 API 响应中递归找出首个对象数组并转为可显示行。
func extractRows(resp map[string]any) []map[string]string {
	var found []any
	var walk func(v any)
	walk = func(v any) {
		if found != nil {
			return
		}
		switch x := v.(type) {
		case []any:
			if len(x) > 0 {
				if _, ok := x[0].(map[string]any); ok {
					found = x
				}
			}
		case map[string]any:
			for _, k := range []string{"data", "items", "rows", "files", "services", "images", "users", "groups",
				"rules", "crontabs", "certs", "servers", "swaps", "oom_events", "top_memory", "disks",
				"top_cpu_processes", "top_memory_processes", "jobs", "tree", "overview", "result"} {
				if sub, ok := x[k]; ok {
					walk(sub)
					if found != nil {
						return
					}
				}
			}
			for _, sub := range x {
				walk(sub)
				if found != nil {
					return
				}
			}
		}
	}
	walk(resp)
	if len(found) == 0 {
		obj := resp
		if nested, ok := resp["data"].(map[string]any); ok {
			obj = nested
		}
		out := make([]map[string]string, 0, len(obj))
		for k := range obj {
			if strings.HasPrefix(k, "raw_") || k == "success" || k == "error" {
				continue
			}
			v := MapString(obj, k)
			if v == "" || strings.HasPrefix(v, "[") || strings.HasPrefix(v, "{") {
				continue
			}
			out = append(out, map[string]string{"__key": k, "__summary": k + ": " + v})
		}
		return out
	}
	keys := []string{}
	for _, item := range found {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for k := range obj {
			if !containsStr(keys, k) && !strings.HasPrefix(k, "raw_") {
				keys = append(keys, k)
			}
		}
	}
	if len(keys) > 8 {
		keys = keys[:8]
	}
	out := make([]map[string]string, 0, len(found))
	for i, item := range found {
		obj, ok := item.(map[string]any)
		if !ok {
			continue
		}
		row := map[string]string{"__key": strconv.Itoa(i)}
		var parts []string
		for _, k := range keys {
			v := MapString(obj, k)
			row[k] = v
			if v != "" && len(parts) < 5 {
				parts = append(parts, k+"="+v)
			}
		}
		row["__summary"] = strings.Join(parts, "  ")
		if children, ok := obj["children"].([]any); ok && len(children) > 0 {
			row["__summary"] += fmt.Sprintf("  (%d 子项)", len(children))
		}
		out = append(out, row)
	}
	return out
}

func extractRaw(resp map[string]any, keys []string) string {
	for _, k := range append(keys, "output", "logs", "lines", "message") {
		if v, ok := resp[k].(string); ok && strings.TrimSpace(v) != "" {
			return v
		}
		if data, ok := resp["data"].(map[string]any); ok {
			if v, ok := data[k].(string); ok && strings.TrimSpace(v) != "" {
				return v
			}
		}
	}
	return ""
}

func containsStr(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var _ = mygo.RunOnMain
