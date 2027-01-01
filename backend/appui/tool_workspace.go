package appui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 工具面板保留窗口边距，较大屏幕上限制表格和阅读区的行宽。
func workspacePanel(width, height float32) s.Attr {
	return s.Of(toolDialogPanelStyle(), s.MaxWidth(width), s.MaxHeight(height))
}

func toolWorkspace(panel ui.Element, title string, tabs *ui.Signal[int], labels []string, body, actions func()) {
	var spec *toolSpec
	for i := range toolSpecs {
		if toolSpecs[i].Title == title {
			spec = &toolSpecs[i]
			break
		}
	}
	size := panel.Size()
	style := toolDialogPanelStyle()
	if spec != nil {
		switch spec.ID {
		case "ip-list":
			style = workspacePanel(760, 460)
		case "port-query", "crontab", "shell-job-manage":
			style = workspacePanel(960, 610)
		case "command-history", "network-diag":
			style = workspacePanel(1000, 650)
		case "firewall", "user-manage":
			style = workspacePanel(1180, 724)
		case "process-manage", "disk-manage", "disk-partition", "nginx-manage":
			style = workspacePanel(1280, 800)
		case "health-check":
			style = workspacePanel(1120, 760)
		case "monitor", "file-migrate", "cross-server-migrate":
			style = workspacePanel(1360, 840)
		}
	}
	panel.Style(style)
	ui.Row().Style(dialogHeaderSt, s.Padding(0, 50, 0, 20), s.Justify(s.Start), s.Gap(12), s.Shrink(0)).Children(func() {
		if tabs == nil {
			ui.Text(title).Style(titleSt, s.NoWrap(true))
			if spec != nil && toolDetails[spec.ID].summary != "" {
				ui.Show(func() bool { return size.Get().Width >= 600 }, func() {
					ui.Box().Style(s.Width(1), s.Height(14), s.Background(colBorder))
					ui.Text(toolDetails[spec.ID].summary).Style(subtleSt, s.SingleLine(true), s.MinWidth(0))
				})
			}
			return
		}
		// 空间不足时保留标题和关闭按钮，所有页签通过同一菜单切换。
		ui.Show(func() bool { w := size.Get().Width; return w > 0 && w < float32(272+len(labels)*106) }, func() {
			ui.Text(title).Style(titleSt, s.NoWrap(true))
			ui.Spacer()
			ui.Dynamic(func() {
				actionMenu(labels[tabs.Get()], btnRegular, func(m *ui.Menu) {
					for i, label := range labels {
						m.Item(label).OnClick(func() { tabs.Set(i) })
					}
				})
			})
		}, func() { centeredDialogTabs(title, tabs, labels) })
	})
	ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Padding(16, 20), s.Dynamic(func() s.Attr {
		v := size.Get()
		if v.Width < 820 || v.Height < 540 {
			return s.Of(s.Padding(10, 12), s.Gap(8))
		}
		return s.Attr{}
	})).Children(func() { body(); moduleActions(actions) })
}

// 按文本行数估算初始高度；长行和超长输出可在只读区域内滚动。
func textDialogHeight(text string, base, limit float32) float32 {
	lines := 0
	for line := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
		lines += 1 + utf8.RuneCountInString(line)/78
		if base+float32(lines)*20 >= limit {
			return limit
		}
	}
	return min(limit, base+float32(max(lines, 4))*20)
}

func outputDialog(open *ui.Signal[bool], title, summary, output string, width, limit float32) {
	h := float32(144)
	if summary != "" {
		h += 44
	}
	boundedDialog(open, title, width, textDialogHeight(output, h, limit), func() {
		if summary != "" {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(10, 12), s.Gap(8), s.Radius(8), s.Background(colAccentSoft), s.Shrink(0)).Children(func() {
				drawerGlyph(iconCheckSVG, 16, drawerGreen)
				ui.Text(summary).Style(s.TextColor(drawerGreen), s.FontWeight(s.Medium), s.FontSize(13), s.SingleLine(true), s.MinWidth(0)).Tooltip(summary)
			})
		}
		ui.TextArea(ui.NewSignal(output)).ReadOnly(true).Placeholder("暂无输出").Style(monoSt, s.FontSize(12), s.Width(s.Fill), s.MinHeight(64), s.Grow(1), s.Padding(12), s.Radius(8), s.Background(colSidebar), s.BorderColor(colBorder))
	}, func() {
		dlgDefaultButton("复制结果", func() {
			text := output
			if summary != "" {
				text = summary + "\n" + output
			}
			ui.Current().WriteClipboard(text)
			toast("已复制")
		})
		dlgPrimaryButton("关闭", func() { open.Set(false) })
	})
}

func hostDialog(panel ui.Element, id string, width float32, loading *ui.Signal[bool], load, body func()) {
	panel.Style(compactPanelStyle(width))
	fg, bg := drawerTint(toolByID(id))
	ui.Row().Style(dialogHeaderSt, s.Justify(s.Start), s.Gap(10), s.Padding(0, 56, 0, 18), s.Shrink(0)).Children(func() {
		ui.Box().Style(s.Width(30), s.Height(30), s.Radius(8), s.Background(bg), s.Align(s.Center), s.Justify(s.Center)).Children(func() { drawerGlyph(toolDetails[id].symbol, 17, fg) })
		ui.Text(toolByID(id).Title).Style(titleSt)
		ui.Spacer()
		listButton("刷新", btnDefault, load).Disabled(loading.Get)
	})
	ui.Column().Style(dialogBodySt, s.Padding(14), s.Gap(10), s.Background(colSidebar)).Children(func() {
		ui.Dynamic(func() {
			if loading.Get() {
				ui.Row().Style(s.Width(s.Fill), s.Height(132), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() { ui.Spinner(); ui.Text("加载中…").Style(subtleSt) })
				return
			}
			body()
		})
	})
}

func hostValue(label, value string) {
	if strings.TrimSpace(value) == "" {
		value = "—"
	}
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
		ui.Text(label).Style(subtleSt, s.Width(112), s.Shrink(0))
		ui.Text(value).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.TextColor(colText), s.SingleLine(true)).Tooltip(value)
	})
}

func systemSummary(d sysInfo) {
	card := s.Of(s.Width(s.Fill), s.Padding(14, 16), s.Gap(12), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(9), s.Shrink(0))
	ui.Column().Style(card).Children(func() {
		hostValue("主机名", d.Hostname)
		hostValue("操作系统", d.OS)
		hostValue("内核版本", d.Kernel)
		hostValue("系统架构", d.Arch)
	})
	ui.Column().Style(card).Children(func() {
		hostValue("CPU 核心数", strconv.Itoa(d.CPUCount))
		if d.MemoryTotal != "" {
			hostValue("内存总量", d.MemoryTotal)
		}
		hostValue("平均负载", d.Load)
		hostValue("运行时长", d.Uptime)
		hostValue("时区", d.Timezone)
	})
}
