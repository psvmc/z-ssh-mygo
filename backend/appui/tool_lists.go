package appui

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"time"
)

// 三个查询窗口共用工具栏、筛选计数和加载状态。
func toolListView[T any](items *ui.Signal[[]T], loading *ui.Signal[bool], loadError *ui.Signal[string], refresh func(),
	title, hint, empty string, options []string, status func(), match func(T, string, string) bool, render func([]T)) {
	keyword, filter := ui.NewSignal(""), ui.NewSignal("")
	dlgToolbar(func() {
		if len(options) > 0 {
			values := append([]string{""}, options[1:]...)
			dlgSelect(filter, values, options, 116)
		}
		dlgSearchInput(keyword, hint, 0)
		dlgDefaultButton("刷新", refresh).Disabled(loading.Get)
	})
	ui.Dynamic(func() {
		if loading.Get() {
			dlgEmpty("正在读取" + title + "…")
			return
		}
		if msg := loadError.Get(); msg != "" {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12))).Children(func() {
				icon("warning", 24, colWarningText)
				ui.Text(msg).Style(s.Of(subtleSt, s.MaxWidth(s.Percent(85))))
				dlgDefaultButton("重试", refresh)
			})
			return
		}
		all := items.Get()
		q, f := strings.ToLower(strings.TrimSpace(keyword.Get())), filter.Get()
		rows := make([]T, 0, len(all))
		for _, v := range all {
			if match(v, f, q) {
				rows = append(rows, v)
			}
		}
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Shrink(0))).Children(func() {
			ui.Text(title).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText)))
			dlgTag(fmt.Sprintf("显示 %d / %d 条", len(rows), len(all)), colTextMuted, colMuted)
			ui.Spacer()
			if status != nil {
				status()
			}
		})
		dlgTableWrap(func() {
			if len(all) == 0 {
				dlgEmpty(empty)
				return
			}
			if len(rows) == 0 {
				dlgEmpty("没有匹配的结果，请调整筛选条件")
				return
			}
			render(rows)
		})
	})
}

func toolCell(value string) {
	if value == "" {
		ui.Text("—").Style(subtleSt)
		return
	}
	ui.Text(value).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.MinWidth(0), s.SingleLine(true))).Tooltip(value)
}
func toolCopy(label, value string) {
	listButton(label, btnInfo, func() { ui.Current().WriteClipboard(value); toast("已复制") })
}
func (v ipItem) protocol() string {
	if v.Family == "inet6" || strings.Contains(v.Address, ":") {
		return "IPv6"
	}
	return "IPv4"
}
func (v ipItem) addressType() string {
	if v.IPType != "" {
		return v.IPType
	}
	return inferIPType(v.Address)
}
func ipAddressView(items *ui.Signal[[]ipItem], loading *ui.Signal[bool], loadError *ui.Signal[string], refresh func()) {
	toolListView(items, loading, loadError, refresh, "地址列表", "搜索网卡、地址或类型", "暂无 IP 地址", []string{"全部协议", "IPv4", "IPv6"}, nil,
		func(v ipItem, f, q string) bool {
			return (f == "" || f == v.protocol()) && strings.Contains(strings.ToLower(v.Interface+" "+v.Address+" "+v.addressType()+" "+v.protocol()), q)
		}, func(rows []ipItem) {
			cols := []ui.TableColumn{{Title: "网卡", Width: 150}, {Title: "IP 地址", MinWidth: 220}, {Title: "协议", Width: 92, Align: s.Center}, {Title: "地址类型", Width: 106, Align: s.Center}, {Title: "操作", Width: 108, Align: s.Center}}
			ui.Table(rows, func(v ipItem) string { return v.Interface + "|" + v.Address }, cols, func(v ipItem, col int) {
				switch col {
				case 0:
					toolCell(v.Interface)
				case 1:
					toolCell(v.Address)
				case 2:
					dlgTag(v.protocol(), colTextMuted, colMuted)
				case 3:
					tp := v.addressType()
					fg, bg := colTextMuted, colMuted
					switch tp {
					case "公网":
						fg, bg = buttonColors[btnSuccess].text, colAccentSoft
					case "内网":
						fg, bg = colInfoText, colInfoSoft
					case "Docker":
						fg, bg = colPurpleText, colPurpleSoft
					}
					dlgTag(tp, fg, bg)
				case 4:
					toolCopy("复制地址", v.Address)
				}
			}).RowHeight(42).Label("IP 列表")
		})
}

func (v shellJob) kindLabel() string {
	switch v.Kind {
	case "foreground":
		return "前台"
	case "background":
		return "后台"
	case "suspended":
		return "挂起"
	}
	return "未知"
}
func (v shellJob) stateLabel() string {
	switch v.State {
	case "Running":
		return "运行中"
	case "Stopped":
		return "已暂停"
	default:
		return v.State
	}
}

func shellJobsView(items *ui.Signal[[]shellJob], loading *ui.Signal[bool], loadError *ui.Signal[string], busy, suspended *ui.Signal[bool], refresh func(), act func(string, int)) {
	toolListView(items, loading, loadError, refresh, "Shell 任务", "搜索命令、PID 或状态", "暂无 Shell 任务", []string{"全部任务", "前台", "后台", "挂起"}, func() {
		if busy.Get() {
			dlgTag("终端忙碌", colWarningText, colWarningSoft)
		} else if suspended.Get() {
			dlgTag("已暂停前台任务", colInfoText, colInfoSoft)
		}
	}, func(v shellJob, f, q string) bool {
		return (f == "" || f == v.kindLabel()) && strings.Contains(strings.ToLower(fmt.Sprintf("%s %d %d %s %s", v.kindLabel(), v.JobNum, v.PID, v.Command, v.State+" "+v.stateLabel())), q)
	}, func(rows []shellJob) {
		cols := []ui.TableColumn{{Title: "作业号", Width: 74, Align: s.Center}, {Title: "PID", Width: 84}, {Title: "类型", Width: 74, Align: s.Center}, {Title: "状态", Width: 108}, {Title: "命令", MinWidth: 160}, {Title: "操作", Width: 204, Align: s.Center}}
		ui.Table(rows, func(v shellJob) string { return fmt.Sprintf("%s|%d|%d", v.Kind, v.JobNum, v.PID) }, cols, func(v shellJob, col int) {
			switch col {
			case 0, 1:
				n := v.JobNum
				if col == 1 {
					n = v.PID
				}
				if n > 0 {
					toolCell(strconv.Itoa(n))
				} else {
					toolCell("")
				}
			case 2:
				fg, bg := colInfoText, colInfoSoft
				if v.Kind == "suspended" {
					fg, bg = colWarningText, colWarningSoft
				} else if v.Kind == "background" {
					fg, bg = colPurpleText, colPurpleSoft
				}
				dlgTag(v.kindLabel(), fg, bg)
			case 3:
				switch v.State {
				case "Running":
					dlgTag(v.stateLabel(), buttonColors[btnSuccess].text, colAccentSoft)
				case "Stopped":
					dlgTag(v.stateLabel(), colWarningText, colWarningSoft)
				default:
					toolCell(v.State)
				}
			case 4:
				toolCell(v.Command)
			case 5:
				ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center))).Children(func() {
					if v.Command != "" {
						toolCopy("复制", v.Command)
					}
					if v.Kind == "foreground" {
						listButton("转后台", btnWarning, func() { act("to_background", v.JobNum) })
						return
					}
					if v.JobNum > 0 {
						listButton("转前台", btnInfo, func() { act("fg", v.JobNum) })
						if v.Kind == "suspended" {
							listButton("转后台", btnSuccess, func() { act("bg", v.JobNum) })
						}
					}
				})
			}
		}).RowHeight(40).Label("后台任务")
	})
}

func commandHistoryView(items *ui.Signal[[]commandHistoryItem], loading *ui.Signal[bool], loadError *ui.Signal[string], refresh func(), run func(string)) {
	toolListView(items, loading, loadError, refresh, "历史记录", "搜索命令或执行日期", "暂无历史命令", nil, nil,
		func(v commandHistoryItem, _, q string) bool {
			return strings.Contains(strings.ToLower(v.Command+" "+v.ExecutedAt), q)
		},
		func(rows []commandHistoryItem) {
			cols := []ui.TableColumn{{Title: "序号", Width: 66, Align: s.Center}, {Title: "命令", MinWidth: 200}}
			ids := make([]int, len(rows))
			for i, v := range rows {
				ids[i] = i
				if len(cols) == 2 && v.ExecutedAt != "" {
					cols = append(cols, ui.TableColumn{Title: "执行时间", Width: 174})
				}
			}
			cols = append(cols, ui.TableColumn{Title: "操作", Width: 178, Align: s.Center})
			ui.Table(ids, func(i int) int { return i }, cols, func(i, col int) {
				v := rows[i]
				switch col {
				case 0:
					ui.Text(strconv.Itoa(i + 1)).Style(subtleSt)
				case 1:
					toolCell(v.Command)
				case len(cols) - 1:
					ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
						toolCopy("复制命令", v.Command)
						listButton("重新执行", btnSuccess, func() { run(v.Command) })
					})
				default:
					stamp := v.ExecutedAt
					if ts, err := time.Parse(time.RFC3339, stamp); err == nil {
						stamp = ts.Format("2006-01-02 15:04:05")
					}
					toolCell(stamp)
				}
			}).RowHeight(40).OnActivate(func(i int) { run(rows[i].Command) }).Label("历史命令")
		})
}
