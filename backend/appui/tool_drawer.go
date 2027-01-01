package appui

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var toolGroups = []string{"服务与容器", "网络", "系统监控", "主机管理", "日志与记录", "文件工具"}

type toolDetail struct {
	symbol           *ui.SVG
	summary, aliases string
}

var toolDetails = map[string]toolDetail{
	"service-list":         {parseIcon(`<rect x="3" y="3" width="18" height="7" rx="2"/><rect x="3" y="14" width="18" height="7" rx="2"/><path d="M7 6.5h1M7 17.5h1"/>`), "查看状态，启动或重启服务", "systemctl systemd 停止"},
	"crontab":              {iconTimerSVG, "管理 Cron 计划与执行命令", "cron 计划任务"},
	"docker":               {parseIcon(`<path d="M2 12h14c.9 0 1.7-.2 2.3-.7-.5-1.4-.2-2.7.3-3.5 1.4.6 2 1.7 2 2.9l2 .2c-.3 1.6-1.8 2.6-3.5 2.5C17 18 13 20 8.5 20 4 20 2 17 2 12Z"/><path d="M4 12V8h12v4M7 12V4h6v8M10 4v8M6 15h.3"/>`), "容器、镜像与 Compose 项目", "registry 镜像源 拉取"},
	"nginx-manage":         {parseIcon(`<path d="m12 2 9 5v10l-9 5-9-5V7Z"/><path d="M8.5 16V8l7 8V8"/>`), "管理站点、反向代理与证书", "ssl https 域名"},
	"ip-list":              {iconConnectionSVG, "查看网卡与内外网地址", "ipv4 ipv6 公网 内网"},
	"port-query":           {iconSwitchSVG, "查找监听端口与占用进程", "tcp udp pid socket"},
	"network-diag":         {parseIcon(`<circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c-5 5-5 13 0 18 5-5 5-13 0-18Z"/>`), "Ping、DNS、HTTP 与路由", "连通性 域名"},
	"firewall":             {parseIcon(`<path d="m12 2 8 3v6c0 5-4 9-8 11-4-2-8-6-8-11V5Z"/><path d="m8 11 3 3 5-5"/>`), "查看和配置访问规则", "iptables 安全"},
	"system-info":          {iconPlatformSVG, "主机、系统版本与内核", "linux 架构"},
	"health-check":         {parseIcon(`<rect x="2.5" y="4" width="19" height="14" rx="2.5"/><path d="M6 11h3l2-4 3 7 2-3h2M8 21h8M12 18v3"/>`), "一键检查资源、服务与系统配置状态", "体检 健康 巡检 异常"},
	"monitor":              {parseIcon(`<rect x="2" y="4" width="20" height="14" rx="2"/><path d="M5 11h3l2-4 3 8 2-4h4M8 21h8M12 18v3"/>`), "跟踪 CPU、内存与磁盘使用率", "性能 排行"},
	"memory-diagnose":      {parseIcon(`<rect x="2" y="6" width="20" height="11" rx="2"/><path d="M6 10v3m4-3v3m4-3v3m4-3v3M6 17v2m4-2v2m4-2v2m4-2v2"/>`), "检查内存不足与 Swap 事件", "缓存 交换空间"},
	"process-manage":       {iconCpuSVG, "查看资源占用，结束进程", "cpu pid kill"},
	"shell-job-manage":     {parseIcon(`<rect x="2" y="4" width="20" height="16" rx="2"/><path d="m6 9 3 3-3 3m6 0h5"/>`), "切换 Shell 前后台作业", "jobs fg bg"},
	"user-manage":          {iconUserSVG, "管理账号、密码与用户组", "权限 sudo"},
	"time-sync":            {iconClockSVG, "设置时区并同步系统时间", "时间 校时"},
	"disk-manage":          {iconCoinSVG, "查看磁盘层级、LVM，并管理分区与逻辑卷", "硬盘 lvm 分区 格式化 扩容"},
	"dir-usage":            {iconFolderOpenSVG, "分析目录空间，定位大文件", "大小 磁盘"},
	"journal-log":          {iconNotebookSVG, "按服务和时间查看日志", "journalctl systemd"},
	"log-analysis":         {iconDataAnalysisSVG, "汇总日志中的错误与警告", "error warn"},
	"command-history":      {parseIcon(`<path d="M3 4v6h6M3 10a9 9 0 1 1 1 7M12 7v5l3 2"/>`), "查找并重新执行命令", "history shell"},
	"file-migrate":         {iconFolderSVG, "在当前服务器内迁移文件", "移动 目录"},
	"cross-server-migrate": {iconUploadSVG, "在服务器之间传输文件", "scp 推送 拉取"},
	"batch-replace":        {iconMagicSVG, "预览并批量替换文件内容", "文本 搜索"},
}

var drawerStar = parseIcon(`<path d="m12 2.7 2.9 5.9 6.5.9-4.7 4.6 1.1 6.5-5.8-3-5.8 3 1.1-6.5-4.7-4.6 6.5-.9Z"/>`)
var drawerStarFilled = parseIcon(`<path fill="currentColor" d="m12 2.7 2.9 5.9 6.5.9-4.7 4.6 1.1 6.5-5.8-3-5.8 3 1.1-6.5-4.7-4.6 6.5-.9Z"/>`)
var drawerGreen = s.LightDark(s.Hex("#15803d"), nightAccentHover)

func drawerTint(spec *toolSpec) (s.Color, s.Color) {
	switch spec.ID {
	case "docker", "service-list", "port-query", "system-info", "disk-manage", "cross-server-migrate":
		return colInfoText, colInfoSoft
	case "crontab", "network-diag", "process-manage", "disk-partition", "log-analysis", "batch-replace":
		return colPurpleText, colPurpleSoft
	case "firewall", "time-sync", "command-history", "shell-job-manage":
		return colWarningText, colWarningSoft
	case "memory-diagnose":
		return colDangerText, colDangerSoft
	}
	return drawerGreen, colAccentSoft
}

func toolMatches(group, query string, favorites []string) []*toolSpec {
	words := strings.Fields(strings.ToLower(query))
	var result []*toolSpec
	for i := range toolSpecs {
		spec := &toolSpecs[i]
		if group == "收藏" {
			if !toolFavorite(favorites, spec.ID) {
				continue
			}
		} else if group != "全部" && group != spec.Group {
			continue
		}
		d := toolDetails[spec.ID]
		hay := strings.ToLower(strings.Join([]string{spec.Title, spec.ID, spec.Group, d.summary, d.aliases}, " "))
		if !slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(hay, w) }) {
			result = append(result, spec)
		}
	}
	return result
}

// 已合并工具的旧收藏 ID 映射到当前 ID，兼容历史布局配置。
var toolFavoriteAliases = map[string]string{"disk-partition": "disk-manage"}

func canonicalToolID(id string) string {
	if v, ok := toolFavoriteAliases[id]; ok {
		return v
	}
	return id
}

func toolFavorite(favorites []string, id string) bool {
	canonical := canonicalToolID(id)
	for _, fav := range favorites {
		if canonicalToolID(fav) == canonical {
			return true
		}
	}
	return false
}

func (a *App) toggleToolFavorite(id string) {
	canonical := canonicalToolID(id)
	next := make([]string, 0, len(a.favoriteTools.Peek())+1)
	removed := false
	for _, fav := range a.favoriteTools.Peek() {
		if canonicalToolID(fav) == canonical {
			removed = true
			continue
		}
		next = append(next, canonicalToolID(fav))
	}
	if !removed {
		next = append(next, canonical)
	}
	a.favoriteTools.Set(next)
	a.saveLayout()
}

func drawerGlyph(g *ui.SVG, size float32, fg s.Color) {
	ui.Icon(g).Style(s.Of(s.Width(size), s.Height(size), s.FontSize(size), s.TextColor(fg)))
}
func toolTile(app *App, spec *toolSpec, open func(*toolSpec)) {
	detail := toolDetails[spec.ID]
	fg, bg := drawerTint(spec)
	hover := ui.NewSignal(false)
	ui.Row().Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(70), s.Align(s.Center), s.Radius(10), s.BorderWidth(1), s.Padding(0, 8, 0, 0), s.Dynamic(func() s.Attr {
		if hover.Get() {
			return s.Of(s.Background(s.LightDark(s.Hex("#f5fdf8"), s.Hex("#2b403f"))), s.BorderColor(colAccent))
		}
		return s.Of(s.Background(colSurface), s.BorderColor(colBorder))
	}))).OnHover(hover.Set).Children(func() {
		ui.Row().Label(spec.Title).Focusable().Style(s.Of(s.Height(s.Fill), s.Grow(1), s.MinWidth(0), s.Padding(0, 4, 0, 13), s.Gap(12), s.Align(s.Center), s.Cursor(s.CursorPointer))).OnClick(func() { open(spec) }).Children(func() {
			ui.Box().Style(s.Of(s.Width(38), s.Height(38), s.Shrink(0), s.Background(bg), s.Radius(10), s.Align(s.Center), s.Justify(s.Center))).Children(func() { drawerGlyph(detail.symbol, 21, fg) })
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
				ui.Text(spec.Title).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.SingleLine(true)))
				ui.Text(detail.summary).Style(s.Of(s.FontSize(12), s.SingleLine(true), s.TextColor(colTextMuted))).Tooltip(detail.summary)
			})
		})
		ui.Dynamic(func() {
			starred := toolFavorite(app.favoriteTools.Get(), spec.ID)
			label, g, color := "收藏", drawerStar, s.LightDark(s.Hex("#94a3b8"), s.Hex("#8e9baa"))
			if starred {
				label, g, color = "取消收藏", drawerStarFilled, colWarningText
			}
			ui.Box().Label(label + spec.Title).Tooltip(label).Focusable().Style(s.Of(s.Width(30), s.Height(34), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer))).OnClick(func() { app.toggleToolFavorite(spec.ID) }).Children(func() { drawerGlyph(g, 16, color) })
		})
	})
}

func toolDrawer(app *App, t *TerminalTab) {
	ui.DialogBase(t.ToolOpen, func(back, panel ui.Element) {
		back.Style(s.Of(s.Align(s.Start), s.Justify(s.Start), s.Background(s.RGBA(15, 23, 42, 0.34))))
		panel.Style(s.Of(s.Width(710), s.MaxWidth(s.Percent(100)), s.Height(s.Fill), s.Background(colSurface), s.Padding(0), s.Gap(0), s.Radius(0), s.Overflow(s.Clip)))
		size := panel.Size()
		keyword, category := t.toolKeyword, t.toolCategory
		ui.Watch(func() [2]string { return [2]string{category.Get(), keyword.Get()} }, func(_, prev [2]string) {
			if prev[0] != "" {
				t.toolScroll.ScrollTo(0, 0)
			}
		})
		open := func(spec *toolSpec) {
			if t.Status.Peek() != "connected" {
				toast("请先连接服务器")
				return
			}
			t.ActiveTool.Set(spec.ID)
			t.ToolOpen.Set(false)
			t.dialogOpen.Set(spec.ID)
		}
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(0, 56, 0, 22), s.Shrink(0), s.Align(s.Center), s.Gap(10))).Children(func() {
			dialogHeaderIcon(termToolbox, btnSuccess)
			ui.Text("常用工具").Style(s.Of(s.FontSize(19), s.TextColor(colText), s.FontWeight(s.Bold)))
			ui.Text(fmt.Sprint(len(toolSpecs))).Style(s.Of(s.Padding(2, 7), s.Background(colMuted), s.Radius(6), s.FontSize(12), s.TextColor(colTextMuted)))
			ui.Spacer()
			ui.Dynamic(func() {
				color := colTextMuted
				label := "未连接"
				switch t.Status.Get() {
				case "connected":
					color = colAccent
					label = "已连接"
				case "connecting", "reconnecting":
					color = colWarningText
					label = "连接中"
				}
				ui.Box().Style(s.Of(s.Width(7), s.Height(7), s.Radius(4), s.Background(color))).Tooltip(label)
				ui.Text(t.ServerName).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted), s.SingleLine(true), s.MaxWidth(s.Percent(38)))).Tooltip(t.ServerName + " · " + label)
			})
			dialogCloseButton(func() { t.ToolOpen.Set(false) })
		})
		var search ui.Element
		focus := ui.NewSignal(false)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(0, 22))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(40), s.Padding(0, 12), s.Align(s.Center), s.Gap(9), s.BorderWidth(1), s.Radius(9), s.Background(colSidebar), s.Dynamic(func() s.Attr {
				if focus.Get() {
					return s.BorderColor(colAccent)
				}
				return s.BorderColor(colBorder)
			}))).Children(func() {
				icon("search", 17, colTextMuted)
				input := ui.TextInput(keyword).Placeholder("搜索工具、用途或命令")
				input.Ref(&search)
				input.OnSubmit(func() {
					if list := toolMatches(category.Peek(), keyword.Peek(), app.favoriteTools.Peek()); len(list) == 1 && strings.TrimSpace(keyword.Peek()) != "" {
						open(list[0])
					}
				}).Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(34), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.TextColor(colText), s.FontSize(14)))
				search.OnFocus(focus.Set)
				ui.Dynamic(func() {
					if keyword.Get() != "" {
						iconButton("close", 24, "清除搜索", func() { keyword.Set(""); search.Focus() })
					}
				})
			})
		})
		openLoad(func() {
			if t.ToolOpen.Peek() {
				search.Focus()
			}
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 22, 0, 22), s.Wrap(true), s.Align(s.Center), s.Justify(s.SpaceBetween), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			for _, name := range append([]string{"全部", "收藏"}, toolGroups...) {
				hover := ui.NewSignal(false)
				ui.Row().Focusable().Style(s.Of(s.Dynamic(func() s.Attr {
					w := size.Get().Width
					if w > 0 && w < 600 {
						share := float32(25)
						if w < 380 {
							share = 50
						}
						return s.Of(s.Width(s.Percent(share)), s.Height(34), s.Justify(s.Center))
					}
					return s.Of(s.Height(42), s.Padding(0, 5))
				}), s.Gap(4), s.Align(s.Center), s.Cursor(s.CursorPointer), s.BorderWidth(0, 0, 1, 0), s.Dynamic(func() s.Attr {
					if category.Get() == name {
						return s.BorderColor(colAccent)
					}
					return s.BorderColor(s.Transparent)
				}))).OnHover(hover.Set).OnClick(func() { category.Set(name) }).Children(func() {
					if name == "收藏" {
						drawerGlyph(drawerStar, 14, colWarningText)
					}
					ui.Text(name).Style(s.Of(s.FontSize(13), s.NoWrap(true), s.Dynamic(func() s.Attr {
						if category.Get() == name {
							return s.Of(s.TextColor(drawerGreen), s.FontWeight(s.Semibold))
						}
						if hover.Get() {
							return s.TextColor(colText)
						}
						return s.TextColor(colTextMuted)
					})))
				})
			}
		})
		ui.Dynamic(func() {
			group, q := category.Get(), keyword.Get()
			cols := 2
			if w := size.Get().Width; w > 0 && w < 600 {
				cols = 1
			}
			var fav []string
			if group == "收藏" {
				fav = app.favoriteTools.Get()
			}
			list := toolMatches(group, q, fav)
			ui.ScrollView().TrackScroll(t.toolScroll).Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(colSidebar), s.Padding(18, 22, 24, 22))).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(22))).Children(func() {
					if len(list) == 0 {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(54, 0), s.Align(s.Center), s.Gap(12))).Children(func() {
							if group == "收藏" && len(fav) == 0 {
								drawerGlyph(drawerStar, 30, colWarningText)
								ui.Text("还没有收藏工具").Style(h2St)
								ui.Text("点击工具右侧的星标即可收藏").Style(subtleSt)
							} else {
								icon("search", 28, colTextMuted)
								ui.Text("没有匹配的工具").Style(h2St)
								ui.Text("试试其他关键词或切换分类").Style(subtleSt)
							}
							dlgDefaultButton("查看全部工具", func() { category.Set("全部"); keyword.Set(""); search.Focus() })
						})
						return
					}
					for _, name := range toolGroups {
						var section []*toolSpec
						for _, spec := range list {
							if spec.Group == name {
								section = append(section, spec)
							}
						}
						if len(section) == 0 {
							continue
						}
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
								ui.Text(name).Style(s.Of(s.TextColor(colText), s.FontSize(14), s.FontWeight(s.Semibold)))
								ui.Textf("%d", len(section)).Style(subtleSt)
							})
							for i := 0; i < len(section); i += cols {
								ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12))).Children(func() {
									for j := i; j < i+cols; j++ {
										if j < len(section) {
											toolTile(app, section[j], open)
										} else {
											ui.Box().Style(s.Of(s.Grow(1), s.Basis(0)))
										}
									}
								})
							}
						})
					}
				})
			})
		})
	})
}
