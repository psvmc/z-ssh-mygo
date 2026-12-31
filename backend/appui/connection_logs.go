package appui

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func registerLogsDialog(a *App) {
	dialogFrameContract(dialogFrameOpts{open: a.LogsDialog, title: "连接日志", width: pxW(1140), height: 88, limitHeight: 720, bodyPad: 14, stretchBody: true, body: func() {
		server := ui.NewSignal("0")
		status := ui.NewSignal("all")
		keyword := ui.NewSignal("")
		loading := ui.NewSignal(true)
		loadError := ui.NewSignal("")
		clearing := ui.NewSignal(false)
		confirm := ui.NewSignal(false)
		detail := ui.NewSignal(false)
		var selected LogItem
		var generation int
		closed := false
		ui.OnCleanup(func() { closed = true })
		load := func() {
			generation++
			ticket, id := generation, server.Peek()
			loading.Set(true)
			loadError.Set("")
			go func() {
				var list []LogItem
				err := a.Client.Get("/api/logs?server_id="+id, &list)
				a.schedule(func() {
					if closed || generation != ticket {
						return
					}
					loading.Set(false)
					if err != nil {
						loadError.Set(err.Error())
						return
					}
					a.Logs.Set(list)
				})
			}()
		}
		ui.Watch(server.Get, func(string, string) { load() })
		dlgToolbar(func() {
			ui.Dynamic(func() {
				values, labels := []string{"0"}, []string{"全部服务器"}
				for _, srv := range a.Servers.Get() {
					values = append(values, strconv.FormatInt(srv.ID, 10))
					labels = append(labels, srv.Name)
				}
				dlgSelect(server, values, labels, 158)
			})
			dlgSelect(status, []string{"all", "success", "failed"}, []string{"全部状态", "成功", "失败"}, 114)
			dlgSearchInput(keyword, "搜索服务器、地址、协议或消息", 0)
			dlgDefaultButton("刷新", load).Disabled(loading.Get)
			dlgDangerButton("清空日志", func() { confirm.Set(true) }).Disabled(func() bool { return loading.Get() || clearing.Get() || loadError.Get() != "" || len(a.Logs.Get()) == 0 })
		})
		ui.Dynamic(func() {
			if loading.Get() {
				dlgEmpty("正在读取连接日志…")
				return
			}
			if msg := loadError.Get(); msg != "" {
				dlgEmpty("读取连接日志失败").Children(func() { ui.Text(msg).Style(subtleSt); dlgDefaultButton("重试", load) })
				return
			}
			logRows(a.Logs.Get(), status.Get(), keyword.Get(), func() { keyword.Set(""); status.Set("all") }, func(v LogItem) { selected = v; detail.Set(true) })
		})
		modalDialog(detail, "日志详情", 560, func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
				logResult(selected.Status)
				toolCell(strings.ToUpper(selected.Type))
				ui.Spacer()
				ui.Text(logTime(selected.ConnectedAt)).Style(subtleSt)
			})
			ui.Text(selected.ServerName).Style(titleSt)
			ui.Text(selected.Host).Style(subtleSt)
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12), s.Radius(8), s.Background(colSidebar), s.Gap(10))).Children(func() {
				ui.Text(selected.Message).Style(s.Of(s.Width(s.Fill), s.TextColor(colText), s.FontSize(13)))
				moduleActions(func() { toolCopy("复制消息", selected.Message) })
			})
		}, nil)
		modalDialog(confirm, "清空日志", 460, func() {
			scope := "全部服务器"
			if id := server.Peek(); id != "0" {
				scope = "服务器 #" + id
				for _, v := range a.Servers.Peek() {
					if strconv.FormatInt(v.ID, 10) == id {
						scope = "服务器「" + v.Name + "」"
						break
					}
				}
			}
			ui.Text("确定清空" + scope + "的全部连接日志吗？").Style(s.Of(s.TextColor(colText), s.FontWeight(s.Semibold)))
			ui.Text("清空范围包括未显示的历史记录，不受状态和搜索条件限制。此操作不可恢复。").Style(s.Of(s.Width(s.Fill), s.FontSize(13), s.TextColor(colDangerText)))
		}, func() {
			dlgDefaultButton("取消", func() { confirm.Set(false) })
			dlgDangerButton("确认清空", func() {
				id := server.Peek()
				confirm.Set(false)
				clearing.Set(true)
				go func() {
					err := a.Client.Delete("/api/logs?server_id="+id, nil)
					a.schedule(func() {
						if closed {
							return
						}
						clearing.Set(false)
						if err != nil {
							toastError(err)
							return
						}
						load()
						toast("日志已清空")
					})
				}()
			})
		})
	}})
}

func logTime(raw string) string {
	// SQLite CURRENT_TIMESTAMP 使用 UTC，驱动也可能返回带时区的 RFC3339。
	for _, layout := range []string{time.RFC3339, time.DateTime, "2006-01-02 15:04:05 -0700 MST"} {
		if stamp, err := time.Parse(layout, raw); err == nil {
			return stamp.Local().Format(time.DateTime)
		}
	}
	return raw
}

func logResult(status string) {
	if status == "success" {
		dlgTag("成功", buttonColors[btnSuccess].text, colAccentSoft)
	} else {
		dlgTag("失败", colDangerText, colDangerSoft)
	}
}

func logRows(all []LogItem, status, keyword string, reset func(), show func(LogItem)) {
	q := strings.ToLower(strings.TrimSpace(keyword))
	rows := make([]LogItem, 0, len(all))
	success := 0
	for _, v := range all {
		if status != "all" && v.Status != status {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(strings.Join([]string{v.ServerName, v.Host, v.Type, v.Message}, " ")), q) {
			continue
		}
		rows = append(rows, v)
		if v.Status == "success" {
			success++
		}
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Shrink(0))).Children(func() {
		ui.Text("连接记录").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText)))
		ui.Textf("显示 %d / %d 条", len(rows), len(all)).Style(subtleSt)
		ui.Text("最多显示最近 100 条").Style(subtleSt)
		ui.Spacer()
		dlgTag(fmt.Sprintf("成功 %d", success), buttonColors[btnSuccess].text, colAccentSoft)
		dlgTag(fmt.Sprintf("失败 %d", len(rows)-success), colDangerText, colDangerSoft)
	})
	dlgTableWrap(func() {
		if len(all) == 0 {
			dlgEmpty("暂无连接日志")
			return
		}
		if len(rows) == 0 {
			dlgEmpty("没有匹配的连接记录").Children(func() { dlgDefaultButton("重置筛选", reset) })
			return
		}
		cols := []ui.TableColumn{
			{Title: "连接时间（本地）", Width: 160},
			{Title: "服务器 / 地址", MinWidth: 150},
			{Title: "协议", Width: 70, Align: s.Center},
			{Title: "状态", Width: 66, Align: s.Center},
			{Title: "消息", MinWidth: 120},
			{Title: "操作", Width: 90, Align: s.Center},
		}
		dialogTable(rows, func(v LogItem) int64 { return v.ID }, cols, func(v LogItem, col int) {
			switch col {
			case 0:
				toolCell(logTime(v.ConnectedAt))
			case 1:
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(3), s.MinWidth(0))).Children(func() {
					ui.Text(v.ServerName).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText), s.SingleLine(true))).Tooltip(v.ServerName)
					ui.Text(v.Host).Style(s.Of(subtleSt, s.SingleLine(true))).Tooltip(v.Host)
				})
			case 2:
				fg, bg := colInfoText, colInfoSoft
				if strings.EqualFold(v.Type, "rdp") {
					fg, bg = colPurpleText, colPurpleSoft
				}
				dlgTag(strings.ToUpper(v.Type), fg, bg)
			case 3:
				logResult(v.Status)
			case 4:
				color := colTextMuted
				if v.Status == "failed" {
					color = colDangerText
				}
				ui.Text(v.Message).Style(s.Of(s.FontSize(13), s.TextColor(color), s.MinWidth(0), s.SingleLine(true))).Tooltip(v.Message)
			case 5:
				listButton("日志详情", btnInfo, func() { show(v) })
			}
		}).RowHeight(54).OnActivate(show).Label("连接记录列表")
	})
}
