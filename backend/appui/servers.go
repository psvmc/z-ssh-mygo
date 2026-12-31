package appui

import (
	"encoding/json"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

// moreMenuIcons 服务器列表「更多」下拉菜单的小图标（模板图标跟随文字颜色）。
var moreMenuIcons = func() map[*ui.SVG]ui.MenuIcon {
	icons := make(map[*ui.SVG]ui.MenuIcon)
	for _, svg := range []*ui.SVG{iconDocumentSVG, iconListSVG, iconMonitorSVG, iconSettingSVG, iconToolsSVG, iconInfoSVG} {
		if glyph, err := mygo.NewMenuIconSVG(svg, true); err == nil {
			icons[svg] = glyph
		}
	}
	return icons
}()

// serverManageView 复刻参考 ServerManagePanel：
// 左侧可调宽度分组树；右侧上方为搜索与操作区，下方为服务器列表（头部标题+类型筛选+导出+表格）。
func serverManageView(a *App) ui.Element {
	return ui.Column().Style(s.Of(fullSize, s.Gap(0), s.Background(colBG))).Children(func() {
		// ---- 主体：左侧分组 + 右侧（上搜索、下列表） ----
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.Align(s.Stretch))).Children(func() {
			// 分组侧栏（参考 sidebar：sidebar 背景、1px 右边框）
			ui.Column().Style(s.Of(s.Dynamic(func() s.Attr { return s.Width(a.Sidebar.Get()) }), s.MinWidth(180), s.Height(s.Fill),
				s.Background(colSidebar), s.BorderWidth(0, 1, 0, 0), s.BorderColor(colBorder))).Children(func() {
				// sidebar-header：14/18/14/16 内边距、surface 背景、底部边框
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(14, 18, 14, 16), s.Align(s.Center),
					s.Justify(s.SpaceBetween), s.Background(colSurface),
					s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
					ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
						icon("folder-open", 15, colAccent)
						ui.Text("分组").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText),
							s.LetterSpacing(0.4)))
					})
					ui.Box().Style(s.Of(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
						s.Cursor(s.CursorPointer))).Tooltip("添加分组").OnClick(func() { a.openGroupDialog(0) }).Children(func() {
						icon("folder-add", 15, colTextMuted)
					})
				})
				// 多级分组树：按 parent_id 递归嵌套，服务器按分组归属显示在分组下
				ui.Dynamic(func() {
					ui.ScrollView().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Padding(8, 12, 12, 12))).Children(func() {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(1))).Children(func() {
							for _, root := range a.groupTreeSnapshot() {
								groupNodeView(a, root, 0)
							}
						})
					})
				})
			})

			resizeHandle(a.Sidebar, 180, 480, 1, a.saveLayout)
			// 右侧内容区（.main-content：10px 内边距）
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(10), s.Gap(10),
				s.Background(colBG))).Children(func() {
				// 搜索与操作行
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(40), s.Gap(8), s.Align(s.Center), s.Shrink(0))).Children(func() {
					ui.Dynamic(func() {
						label := "最近连接"
						if a.recentFirst.Get() {
							label = "默认排序"
						}
						dlgDefaultButton(label, func() { a.recentFirst.Set(!a.recentFirst.Peek()) })
					})
					// 搜索框
					ui.Row().Style(s.Of(s.Width(440), s.Height(32), s.MaxWidth(440), s.MinWidth(160), s.Radius(8),
						s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Align(s.Center),
						s.Padding(0, 8), s.Gap(6))).Children(func() {
						icon("search", 14, colTextMuted)
						ui.TextInput(a.Keyword).Placeholder("搜索名称或 IP…").
							Style(s.Of(s.Grow(1), s.MinWidth(0), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0)))
						ui.Show(func() bool { return a.Keyword.Get() != "" }, func() {
							ui.Text("×").Style(subtleSt).OnClick(func() { a.Keyword.Set("") })
						})
					})
					ui.Spacer()
					// 更多（下拉：导入/导出、连接日志、状态监控、同步设置、偏好设置、应用简介）
					ui.Box().Label("更多").Tooltip("更多").Children(func() { icon("more", 16, colText) }).PopoverMenuButton(func(m *ui.Menu) {
						styleMenu(m)
						m.Item("导入/导出").Icon(moreMenuIcons[iconDocumentSVG]).OnClick(func() { a.ImportDialog.Set(true) })
						m.Item("连接日志").Icon(moreMenuIcons[iconListSVG]).OnClick(func() { a.openLogsDialog() })
						m.Item("状态监控").Icon(moreMenuIcons[iconMonitorSVG]).OnClick(func() { a.openStatusDialog() })
						m.Item("同步设置").Icon(moreMenuIcons[iconSettingSVG]).OnClick(func() { a.openSyncDialog() })
						m.Item("偏好设置").Icon(moreMenuIcons[iconToolsSVG]).OnClick(func() { a.openPrefsDialog() })
						m.Separator()
						m.Item("应用简介").Icon(moreMenuIcons[iconInfoSVG]).OnClick(func() { a.AboutDialog.Set(true) })
					}).Style(s.Of(buttonStyle(btnDefault, btnRegular), s.Width(34), s.Padding(0)))
					actionButton("+ 添加服务器", btnPrimary, btnRegular, func() { a.openServerDialog(0) })
				})
				// 服务器面板（白底、圆角 10、边框、阴影）
				ui.Column().Style(s.Of(s.Grow(1), s.MinHeight(0), s.Background(colSurface), s.Radius(10),
					s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Clip),
					s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}))).Children(func() {
					// server-panel__header：padding 12/14，底部边框
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(12), s.Align(s.Center),
						s.Justify(s.SpaceBetween), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
						// 左侧：标题 + 副标题 + 当前分组操作
						ui.Row().Style(s.Of(s.Gap(12), s.Align(s.Center), s.MinWidth(0))).Children(func() {
							ui.Box().Style(s.Of(s.Width(40), s.Height(40), s.Radius(10), s.Align(s.Center),
								s.Justify(s.Center), s.Background(colAccentSoft))).Children(func() {
								icon("monitor", 20, colAccentHover)
							})
							ui.Column().Style(s.Of(s.MinWidth(0), s.Gap(2))).Children(func() {
								ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
									ui.Text(func() string { return a.currentGroupName() }).Style(h2St)
									ui.Show(func() bool { return a.GroupFilter.Get() > 0 }, func() {

										ui.Box().Style(s.Of(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center),
											s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(colBorder),
											s.Background(colSurface), s.Cursor(s.CursorPointer))).Tooltip("编辑分组").
											OnClick(func() { a.openGroupDialog(a.GroupFilter.Peek()) }).Children(func() {
											icon("edit", 14, colAccentHover)
										})
										ui.Box().Style(s.Of(s.Width(28), s.Height(28), s.Radius(6), s.Align(s.Center),
											s.Justify(s.Center), s.BorderWidth(1), s.BorderColor(colBorder),
											s.Background(colSurface), s.Cursor(s.CursorPointer))).Tooltip("删除分组").
											OnClick(func() { a.deleteGroup(a.GroupFilter.Peek()) }).Children(func() {
											icon("delete", 14, colDangerText)
										})
									})
								})
								ui.Text(func() string { return a.serverPanelSubtitle() }).Style(subtleSt)
							})
						})
						// 中间：类型筛选（共 N 台 / SSH / RDP，数量随服务器信号更新）
						ui.Row().Style(s.Of(s.Gap(2), s.Padding(3), s.Radius(10), s.BorderWidth(1),
							s.BorderColor(colBorder), s.Background(colMuted), s.Align(s.Center))).Children(func() {
							ui.Dynamic(func() {
								total, sshN, rdpN := a.serverTypeCounts()
								typeTab(a, "all", "共 "+strconv.Itoa(total)+" 台")
								typeTab(a, "ssh", "SSH "+strconv.Itoa(sshN))
								typeTab(a, "rdp", "RDP "+strconv.Itoa(rdpN))
							})
						})
						// 右侧：导出 Excel
						dlgDefaultButton("导出 Excel", a.exportServers).Disabled(func() bool { return len(a.filteredServersForBind()) == 0 })
					})

					// 服务器表格
					ui.Column().Style(s.Of(s.Grow(1), s.MinHeight(0), s.Background(colSurface))).Children(func() {
						ui.Dynamic(func() {
							if len(a.filteredServersForBind()) == 0 {
								ui.Box().Style(s.Of(s.Height(36), s.Width(s.Fill), s.Overflow(s.Clip))).Children(func() { a.serverTable() })
								ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(12))).Children(func() {
									icon("folder-open", 64, colBorder)
									ui.Text(a.emptyHint()).Style(subtleSt)
									if strings.TrimSpace(a.Keyword.Get()) == "" {
										dlgPrimaryButton("+ 添加服务器", func() { a.openServerDialog(0) })
									}

								})
								return
							}
							a.serverTable()
						})
					})
				})
			})
		})
	})
}

// typeTab 使用浅底分段选择器区分当前连接类型。
func typeTab(a *App, id, label string) {
	active := func() bool { return a.TypeFilter.Get() == id }
	ui.Row().Style(s.Of(s.Height(28), s.Gap(5), s.Padding(0, 10), s.MinWidth(78), s.Radius(6), s.Align(s.Center),
		s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.Background(colSurface), s.TextColor(colAccentHover))
			}
			return s.Of(s.Background(s.Transparent), s.TextColor(colTextMuted))
		}))).OnClick(func() { a.TypeFilter.Set(id) }).Children(func() {
		ui.Icon(svgByName(map[string]string{"all": "list", "ssh": "connection", "rdp": "monitor"}[id])).Style(s.Of(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
			if active() {
				return s.TextColor(colAccentHover)
			}
			return s.TextColor(colTextMuted)
		})))
		ui.Text(label).Style(s.Of(s.FontSize(13), s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.FontWeight(s.Semibold), s.TextColor(colAccentHover))
			}
			return s.TextColor(colTextMuted)
		})))
	})
}

// serverTable 参考 ServerTable：列 # / 类型 / 名称(名称+分组) / 地址(主机+端口) / 用户名 / 操作。
// 行不可选中（去掉整行绿色高亮），仅保留双击连接与操作列按钮。
func (a *App) serverTable() {
	copyOpen := ui.NewSignal(false)
	var target ServerItem
	dialogWithClose(copyOpen, func(panel ui.Element) {
		v := target
		panel.Style(s.Of(dialogSt, s.Width(440), s.MaxWidth(s.Percent(96))))
		ui.Row().Style(dialogHeaderSt).Children(func() { ui.Text("复制连接").Style(titleSt) })
		ui.Column().Style(dialogBodySt).Children(func() {
			ui.Text(v.Name + " · " + v.Username + "@" + v.Host).Style(h2St)
			message := "连接 JSON 包含明文密码，可能保留在剪贴板历史中。请仅粘贴到可信位置。"
			if v.AuthMethod == "key" {
				message = "将复制连接信息和认证方式，不包含 SSH 私钥。"
			}
			ui.Text(message).Style(s.Of(s.Width(s.Fill), s.TextColor(colText)))
		})
		formFooter(func() {
			dlgDefaultButton("取消", func() { copyOpen.Set(false) })
			dlgPrimaryButton("确认复制", func() {
				if err := a.copyServerConnection(v.ID); err != nil {
					toastError(err)
					return
				}
				copyOpen.Set(false)
				toast("连接 JSON 已复制")
			})
		})
	})
	cols := []ui.TableColumn{
		{Title: "#", Width: 40, Align: s.Center},
		{Title: "类型", Width: 52, Align: s.Center},
		{Title: "名称", Width: 0, MinWidth: 120, Sortable: true},
		{Title: "地址", Width: 156, Sortable: true},
		{Title: "用户名", Width: 112},
		{Title: "操作", Width: 182, Align: s.Center},
	}
	rows := a.filteredServersForBind()
	index := map[int64]int{}
	for i, row := range rows {
		index[row.ID] = i + 1
	}
	tb := ui.Table(rows, func(v ServerItem) int64 { return v.ID }, cols, func(v ServerItem, col int) {
		switch col {
		case 0:
			ui.Text(strconv.Itoa(index[v.ID])).Style(subtleSt)
		case 1:
			a.protoBadge(v.Type)
		case 2:
			ui.Column().Style(s.Of(s.Gap(2), s.Cursor(s.CursorPointer))).Tooltip(v.Name + "（双击连接）").OnPointer(func(e ui.PointerEvent) {
				if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
					a.connectRow(v)
				}
			}).Children(func() {
				ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
					ui.Text(v.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText), s.MinWidth(0), s.SingleLine(true))).Tooltip(v.Name)
					copyChip(a, v.Name)
				})
				ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
					if a.shortcuts.Get().Pinned[v.ID] {
						ui.Text("★").Style(s.Of(s.FontSize(13), s.Shrink(0), s.TextColor(colWarningText))).Tooltip("已置顶")
					}
					group := v.GroupName
					if group == "" {
						group = "未分组"
					}
					ui.Text(group).Style(s.Of(subtleSt, s.MinWidth(0), s.SingleLine(true))).Tooltip(group)
				})
			})
		case 3:
			ui.Column().Style(s.Of(s.Gap(2))).Children(func() {
				ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center))).Children(func() {
					ui.Text(v.Host).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.MinWidth(0), s.SingleLine(true))).Tooltip(v.Host)
					copyChip(a, v.Host)
				})
				ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center))).Children(func() {
					ui.Textf("端口 %d", v.Port).Style(subtleSt)
					if stat, ok := a.shortcuts.Get().Recent[v.ID]; ok && v.Type == "ssh" {
						ui.Textf("%d ms", stat.Millis).Style(subtleSt).Tooltip("上次连接耗时 · " + time.UnixMilli(stat.When).Format("01-02 15:04"))
					}
				})
			})
		case 4:
			ui.Text(func() string {
				if v.Username == "" {
					return "—"
				}
				return v.Username
			}()).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
		case 5:
			ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				if v.Type == "rdp" {
					listButton("连接", btnSuccess,
						func() { a.connectServer(v, "rdp") })
				} else {
					listButton("连接", btnSuccess,
						func() { a.openTerminalTab(v.ID, v.Name) })
				}
				listButton("编辑", btnInfo, func() { a.openServerDialog(v.ID) })
				actionMenu("更多", btnList, func(m *ui.Menu) {
					label := "收藏置顶"
					if a.shortcuts.Peek().Pinned[v.ID] {
						label = "取消置顶"
					}
					m.Item(label).OnClick(func() { a.togglePin(v.ID) })
					m.Item("复制连接").OnClick(func() { target = v; copyOpen.Set(true) })
					m.Item("创建副本").OnClick(func() { a.cloneServer(v.ID) })
					m.Item("删除").Danger().OnClick(func() { a.deleteServer(v.ID) })
				})
			})
		}
	}).Sort(a.ServerSort).RowHeight(60).OnActivate(func(v ServerItem) {
		a.connectRow(v)
	}).RowLabel(func(v ServerItem) string { return v.Name + " " + v.Host }).Label("服务器列表")
	// TableElement.Rows 是每行共用的列表，为其设置底部分割线。
	tb.Rows.RowStyle(s.Of(s.Hover(s.Background(colTableHover)), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder)))
}

func (a *App) copyServerConnection(id int64) error {
	// 只解码可复制字段，避免将私钥和数据库内部 ID 带到剪贴板。
	var conn struct {
		Name       string `json:"name"`
		Type       string `json:"type"`
		Host       string `json:"host"`
		Port       int    `json:"port"`
		Username   string `json:"username"`
		Password   string `json:"password"`
		AuthMethod string `json:"auth_method"`
		GroupID    int64  `json:"group_id"`
	}
	if err := a.Client.Get(withQuery("/api/servers/detail", map[string]string{"id": strconv.FormatInt(id, 10)}), &conn); err != nil {
		return err
	}
	data, err := json.MarshalIndent(conn, "", "  ")
	if err != nil {
		return err
	}
	ui.Current().WriteClipboard(string(data))
	return nil
}

func (a *App) connectRow(v ServerItem) {
	if v.Type == "rdp" {
		a.connectServer(v, "rdp")
		return
	}
	a.openTerminalTab(v.ID, v.Name)
}

func copyChip(a *App, text string) ui.Element {
	return ui.Box().Style(s.Of(s.Width(20), s.Height(20), s.Shrink(0), s.Radius(4), s.Hover(s.Background(colMuted)), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), s.Background(s.Transparent))).Tooltip("复制").OnClick(func() {
		if c := ui.Current(); c != nil {
			c.WriteClipboard(text)
		}
		if a != nil {
			a.schedule(func() { toast("已复制") })
		} else {
			toast("已复制")
		}
	}).Children(func() {
		icon("copy", 13, colTextMuted)
	})
}

func (a *App) protoBadge(proto string) ui.Element {
	// 类型列用图标体现：ssh → 连接图标（Linux），rdp → 显示器图标（Windows）。
	label, glyph := proto, "connection"
	bg := colAccentSoft
	border := s.LightDark(s.RGBA(34, 197, 94, 0.25), nightAccent.Alpha(.3))
	fg := colAccentHover
	if proto == "ssh" {
		label = "Linux"
	} else if proto == "rdp" {
		label = "Windows"
		glyph = "monitor"
		bg = colInfoSoft
		border = colInfoBorder
		fg = colInfoText
	}
	return ui.Box().Style(s.Of(s.Width(30), s.Height(30), s.Radius(8), s.Background(bg),
		s.BorderWidth(1), s.BorderColor(border), s.Align(s.Center), s.Justify(s.Center))).
		Tooltip(label + " · " + strings.ToUpper(proto)).Children(func() {
		icon(glyph, 16, fg)
	})
}

func (a *App) currentGroupName() string {
	gid := a.GroupFilter.Get()
	if gid == 0 {
		return "全部服务器"
	}
	for _, g := range a.Groups.Get() {
		if g.ID == gid {
			return g.Name
		}
	}
	return "全部服务器"
}

func (a *App) serverPanelSubtitle() string {
	kw := strings.TrimSpace(a.Keyword.Get())
	if kw != "" {
		return "搜索「" + kw + "」· 共 " + strconv.Itoa(len(a.filteredServersForBind())) + " 条"
	}
	if a.GroupFilter.Get() > 0 {
		return "当前分组下的服务器"
	}
	return "全部服务器，点击左侧分组可筛选"
}

func (a *App) serverTypeCounts() (total, sshN, rdpN int) {
	for _, v := range a.baseServers() {
		total++
		if v.Type == "rdp" {
			rdpN++
		} else {
			sshN++
		}
	}
	return
}

func (a *App) emptyHint() string {
	if kw := strings.TrimSpace(a.Keyword.Get()); kw != "" {
		return "未找到与「" + kw + "」匹配的服务器"
	}
	if typ := a.TypeFilter.Get(); typ != "all" {
		return "当前范围内暂无 " + strings.ToUpper(typ) + " 服务器"
	}
	if a.GroupFilter.Get() > 0 {
		return "当前分组暂无服务器"
	}
	return "还没有服务器，添加一台开始使用吧"
}

func (a *App) baseServers() []ServerItem {
	gid := a.GroupFilter.Get()
	tree := buildGroupTree(a.Groups.Get(), nil, false)
	allowed := map[int64]bool{}
	var walk func(*groupNode, bool)
	walk = func(n *groupNode, include bool) {
		include = include || n.ID == gid
		if include {
			allowed[n.ID] = true
		}
		for _, child := range n.Children {
			walk(child, include)
		}
	}
	walk(tree[0], false)
	kw := strings.ToLower(strings.TrimSpace(a.Keyword.Get()))
	var rows []ServerItem
	for _, v := range a.Servers.Get() {
		if gid > 0 && !allowed[v.GroupID] {
			continue
		}
		if kw != "" && !strings.Contains(strings.ToLower(v.Name+"\x00"+v.Host+"\x00"+v.GroupName+"\x00"+strconv.Itoa(v.Port)), kw) {
			continue
		}
		rows = append(rows, v)
	}
	by := a.ServerSort.Get()
	if by.Column == "" {
		return sortServersByGroupTree(rows, tree)
	}
	zh := collate.New(language.Chinese)
	sort.SliceStable(rows, func(i, j int) bool {
		if by.Descending {
			i, j = j, i
		}
		if by.Column == "地址" {
			return zh.CompareString(rows[i].Host, rows[j].Host) < 0
		}
		return zh.CompareString(rows[i].Name, rows[j].Name) < 0
	})
	return rows
}
func (a *App) filteredServersForBind() []ServerItem {
	rows := a.baseServers()
	pref, recent := a.shortcuts.Get(), a.recentFirst.Get()
	sort.SliceStable(rows, func(i, j int) bool {
		l, r := rows[i].ID, rows[j].ID
		if pref.Pinned[l] != pref.Pinned[r] {
			return pref.Pinned[l]
		}
		return recent && pref.Recent[l].When > pref.Recent[r].When
	})
	typ := a.TypeFilter.Get()
	if typ == "all" {
		return rows
	}
	out := rows[:0]
	for _, v := range rows {
		if v.Type == typ {
			out = append(out, v)
		}
	}
	return out
}
func (a *App) filteredServers() []ServerItem { return a.filteredServersForBind() }

func (a *App) selectedServer(id int64) ServerItem {
	for _, srv := range a.Servers.Peek() {
		if srv.ID == id {
			return srv
		}
	}
	return ServerItem{}
}

func (a *App) deleteGroup(id int64) {
	if id <= 0 {
		return
	}
	ask := ui.NewSignal(true)
	confirmDialog(ask, "删除分组", "确定删除该分组吗？分组下的服务器不会被删除。", "删除", func() {
		go func() {
			err := a.Client.Delete(withQuery("/api/groups", map[string]string{"id": strconv.FormatInt(id, 10)}), nil)
			a.postError(err)
			if err == nil {
				a.refreshGroups()
				a.refreshServers()
				a.autoGitPush()
				a.schedule(func() {
					if a.GroupFilter.Peek() == id {
						a.selectGroup(0)
					}
				})
			}
		}()
	})
}

func (a *App) connectServer(srv ServerItem, connType string) {
	if srv.ID == 0 {
		toast("请先选择服务器")
		return
	}
	go func() {
		start := time.Now()
		err := a.Client.Post(withQuery("/api/connect", map[string]string{
			"id": strconv.FormatInt(srv.ID, 10), "type": connType,
		}), nil, nil)
		if err == nil {
			a.schedule(func() { a.recordConnection(srv.ID, time.Since(start)) })
		} else {
			a.postError(err)
		}
	}()
}

func (a *App) cloneServer(id int64) {
	if id == 0 {
		toast("请先选择服务器")
		return
	}
	go func() {
		err := a.Client.Post(withQuery("/api/servers", map[string]string{
			"action": "clone", "id": strconv.FormatInt(id, 10),
		}), nil, nil)
		if err != nil {
			a.postError(err)
			return
		}
		a.refreshServers()
		a.autoGitPush()
	}()
}

func (a *App) deleteServer(id int64) {
	if id == 0 {
		toast("请先选择服务器")
		return
	}
	srv := a.selectedServer(id)
	ask := ui.NewSignal(true)
	confirmDialog(ask, "删除", "确定删除服务器「"+srv.Name+"」吗？此操作不可撤销。", "删除", func() {
		go func() {
			err := a.Client.Delete(withQuery("/api/servers", map[string]string{
				"id": strconv.FormatInt(id, 10),
			}), nil)
			if err != nil {
				a.postError(err)
				return
			}
			a.refreshServers()
			a.autoGitPush()
		}()
	})
}

func (a *App) openServerDialog(id int64) {
	if a.serverModel != nil {
		if err := a.serverModel.fill(a, id, nil); err != nil {
			toastError(err)
			return
		}
	}
	a.ServerEditing.Set(id)
	a.ServerDialog.Set(true)
}

func (a *App) openGroupDialog(id int64) {
	if a.groupModel != nil {
		a.groupModel.fill(a, id)
	}
	a.GroupEditing.Set(id)
	a.GroupDialog.Set(true)
}

// serverFormModel 服务器表单的响应式模型（打开对话框前填充，视图只读取）。
type serverFormModel struct {
	name        *ui.Signal[string]
	host        *ui.Signal[string]
	port        *ui.Signal[string]
	username    *ui.Signal[string]
	password    *ui.Signal[string]
	privateKey  *ui.Signal[string]
	authMethod  *ui.Signal[string]
	serverType  *ui.Signal[string]
	groupID     *ui.Signal[string]
	localKeys   *ui.Signal[[]localSSHKey]
	selectedKey *ui.Signal[string]
	editing     *ui.Signal[bool]
	editingID   *ui.Signal[int64]
}

func newServerFormModel() *serverFormModel {
	return &serverFormModel{
		name:        ui.NewSignal(""),
		host:        ui.NewSignal(""),
		port:        ui.NewSignal("22"),
		username:    ui.NewSignal(""),
		password:    ui.NewSignal(""),
		privateKey:  ui.NewSignal(""),
		authMethod:  ui.NewSignal("password"),
		serverType:  ui.NewSignal("ssh"),
		groupID:     ui.NewSignal("0"),
		localKeys:   ui.NewSignalFunc([]localSSHKey{}, nil),
		selectedKey: ui.NewSignal(""),
		editing:     ui.NewSignal(false),
		editingID:   ui.NewSignal(int64(0)),
	}
}

func (m *serverFormModel) fill(a *App, id int64, detail *ServerDetail) error {
	d := ServerDetail{GroupID: a.GroupFilter.Peek(), Port: 22, Type: "ssh", AuthMethod: "password"}
	if detail != nil {
		d = *detail
	} else if id > 0 {
		if err := a.Client.Get(withQuery("/api/servers/detail", map[string]string{
			"id": strconv.FormatInt(id, 10),
		}), &d); err != nil {
			return err
		}
	}
	if d.Port <= 0 {
		d.Port = 22
	}
	m.editingID.Set(id)
	m.editing.Set(id > 0)
	m.name.Set(d.Name)
	m.host.Set(d.Host)
	m.port.Set(strconv.Itoa(d.Port))
	m.username.Set(d.Username)
	m.password.Set(d.Password)
	m.privateKey.Set(d.PrivateKey)
	if d.AuthMethod == "" {
		d.AuthMethod = "password"
	}
	m.authMethod.Set(d.AuthMethod)
	if d.Type == "" {
		d.Type = "ssh"
	}
	m.serverType.Set(d.Type)
	m.groupID.Set(strconv.FormatInt(d.GroupID, 10))
	m.localKeys.Set([]localSSHKey{})
	m.selectedKey.Set("")
	return nil
}

type localSSHKey struct {
	Name    string `json:"name"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

// radioRow 参考 el-radio 单选。
func radioRow(sel *ui.Signal[string], val, label string, onPick func()) ui.Element {
	isActive := func() bool { return sel.Get() == val }
	return ui.Row().Style(s.Of(s.Gap(6), s.Align(s.Center), s.Cursor(s.CursorPointer))).OnClick(func() {
		sel.Set(val)
		if onPick != nil {
			onPick()
		}
	}).Children(func() {
		ui.Box().Style(s.Of(s.Width(16), s.Height(16), s.Radius(999), s.BorderWidth(1),
			s.Align(s.Center), s.Justify(s.Center), s.Dynamic(func() s.Attr {
				if isActive() {
					return s.Of(s.Background(colAccent), s.BorderColor(colAccent))
				}
				return s.Of(s.Background(colSurface), s.BorderColor(colBorder))
			}))).Children(func() {
			ui.Show(isActive, func() {
				ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(999), s.Background(colAccentWhite)))
			})
		})
		ui.Text(label).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
	})
}

const serverInputHeight float32 = 36

var serverInputSt = s.Of(inputSt, s.Height(serverInputHeight))

func serverInputRow(label string, content func()) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Center))).Children(func() {
		ui.Text(label).Style(s.Of(s.Width(96), s.FontSize(13), s.TextColor(colText)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(content)
	})
}

// groupSelectField 与侧栏使用同一分组顺序，支持选择子分组。
func groupSelectField(a *App, groupID *ui.Signal[string]) {
	var opts, labels []string
	var visit func(*groupNode, int)
	visit = func(n *groupNode, depth int) {
		opts = append(opts, strconv.FormatInt(n.ID, 10))
		labels = append(labels, strings.Repeat("　", depth)+n.Name)
		for _, child := range n.Children {
			visit(child, depth+1)
		}
	}
	visit(buildGroupTree(a.Groups.Peek(), nil, false)[0], 0)
	dlgSelect(groupID, opts, labels, 0).Style(s.Height(serverInputHeight)).Label("选择所属分组")
}

// 明文显示只在本次编辑期间有效，重新打开表单时默认隐藏。
func serverPasswordInput(password *ui.Signal[string]) {
	visible := ui.NewSignal(false)
	label := func() string {
		if visible.Get() {
			return "隐藏密码"
		}
		return "查看密码"
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.MinWidth(0), s.Align(s.Center))).Children(func() {
		ui.TextInput(password).Placeholder("留空则保持原密码").Password(func() bool { return !visible.Get() }).Style(s.Of(serverInputSt, s.Padding(0, 38, 0, 10)))
		ui.Box().Role(ui.RoleButton).Focusable().Label(label).Tooltip(label).
			Style(s.Of(s.Position(s.Absolute), s.Right(3), s.Width(28), s.Height(26), s.Radius(5), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(colSidebarHover)))).
			OnClick(func() { visible.Set(!visible.Peek()) }).Children(func() {
			ui.Icon(func() *ui.SVG {
				if visible.Get() {
					return iconEyeOffSVG
				}
				return iconEyeSVG
			}).Style(s.Of(s.Width(17), s.Height(17), s.TextColor(colTextMuted)))
		})
	})
}

func (m *serverFormModel) pasteConnection(a *App) {
	var d ServerDetail
	raw := strings.TrimSpace(ui.Current().Clipboard().Text())
	if json.Unmarshal([]byte(raw), &d) != nil || strings.TrimSpace(d.Host) == "" {
		toast("请复制包含 host 的单条连接 JSON")
		return
	}
	d.Host = strings.TrimSpace(d.Host)
	d.Type = strings.ToLower(strings.TrimSpace(d.Type))
	d.AuthMethod = strings.ToLower(strings.TrimSpace(d.AuthMethod))
	if d.Type == "" {
		d.Type = "ssh"
	}
	if d.Type != "ssh" && d.Type != "rdp" {
		toast("连接类型仅支持 SSH 或 RDP")
		return
	}
	if d.AuthMethod != "" && d.AuthMethod != "password" && (d.AuthMethod != "key" || d.Type != "ssh") {
		toast("不支持该认证方式")
		return
	}
	if d.Port < 0 || d.Port > 65535 {
		toast("端口应在 1 到 65535 之间")
		return
	}
	if d.Port == 0 && d.Type == "rdp" {
		d.Port = 3389
	}
	if strings.TrimSpace(d.Name) == "" {
		d.Name = d.Host
	}
	// 跨设备粘贴时，原分组可能不存在。
	group := a.GroupFilter.Peek()
	for _, g := range a.Groups.Peek() {
		if g.ID == d.GroupID {
			group = g.ID
			break
		}
	}
	d.GroupID = group
	d.PrivateKey = ""
	if d.AuthMethod == "key" {
		d.Password = ""
	}
	if err := m.fill(a, 0, &d); err != nil {
		toastError(err)
		return
	}
	if d.AuthMethod == "key" {
		toast("已填入连接信息，请另行选择 SSH 私钥")
		return
	}
	toast("已填入连接信息，请核对后保存")
}

// serverForm 复刻 ServerFormDialog：80% 宽、label-width 96、连接类型/验证方式单选、名称+所属分组、IP+端口、用户名+密码/密钥。
func serverForm(a *App, m *serverFormModel) {
	dialogWithClose(a.ServerDialog, func(panel ui.Element) {
		isEditing := m.editing.Peek()
		title := "添加服务器"
		if isEditing {
			title = "编辑"
		}
		panel.Style(s.Of(s.Width(s.Percent(80)), s.MaxWidth(960), s.MaxHeight(s.Percent(92)), s.Padding(0), s.Gap(0), s.Radius(12),
			s.Overflow(s.Clip), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
			s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Text(title).Style(titleSt)
			if !isEditing {
				ui.Spacer()
				dlgDefaultButton("粘贴连接", func() { m.pasteConnection(a) }).Tooltip("从剪贴板读取连接 JSON，填入当前表单")
			}
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(10), s.Overflow(s.Scroll))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
				formRowWidth("连接类型", 96, func() {
					ui.Row().Style(s.Of(s.Gap(16), s.Align(s.Center))).Children(func() {
						radioRow(m.serverType, "ssh", "SSH", func() {
							m.authMethod.Set("password")
							m.port.Set("22")
						})
						radioRow(m.serverType, "rdp", "RDP", func() {
							m.authMethod.Set("password")
							m.port.Set("3389")
						})
					})
				})
				ui.Show(func() bool { return m.serverType.Get() == "ssh" }, func() {
					formRowWidth("验证方式", 96, func() {
						ui.Row().Style(s.Of(s.Gap(16), s.Align(s.Center))).Children(func() {
							radioRow(m.authMethod, "password", "密码", nil)
							radioRow(m.authMethod, "key", "密钥", nil)
						})
					})
				})
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
				serverInputRow("服务器名称", func() {
					ui.TextInput(m.name).Placeholder("请输入服务器名称").Style(serverInputSt)
				})
				serverInputRow("所属分组", func() {
					groupSelectField(a, m.groupID)
				})
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
				serverInputRow("IP地址", func() {
					ui.TextInput(m.host).Placeholder("请输入IP地址").Style(serverInputSt)
				})
				serverInputRow("端口", func() {
					ui.TextInput(m.port).Placeholder("22").Style(serverInputSt)
				})
			})
			ui.Show(func() bool { return !(m.serverType.Get() == "ssh" && m.authMethod.Get() == "key") }, func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(16))).Children(func() {
					serverInputRow("用户名", func() {
						ui.TextInput(m.username).Placeholder("请输入用户名").Style(serverInputSt)
					})
					ui.Show(func() bool { return m.serverType.Get() == "rdp" || m.authMethod.Get() == "password" }, func() {
						serverInputRow("密码", func() {
							if isEditing {
								serverPasswordInput(m.password)
							} else {
								ui.TextInput(m.password).Placeholder("请输入密码").Password(true).Style(serverInputSt)
							}
						})
					})
				})
			})
			ui.Show(func() bool { return m.serverType.Get() == "ssh" && m.authMethod.Get() == "key" }, func() {
				serverInputRow("用户名", func() {
					ui.TextInput(m.username).Placeholder("请输入用户名").Style(serverInputSt)
				})
				formRowWidth("登录秘钥", 96, func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
						ui.TextArea(m.privateKey).Placeholder("请粘贴私钥内容，或点击下方加载本地私钥").
							Style(s.Of(s.Width(s.Fill), s.MinHeight(96)))
						ui.Row().Style(s.Of(s.Gap(10), s.Align(s.Center), s.Wrap(true))).Children(func() {
							dlgDefaultButton("加载本地秘钥", func() {
								go func() {
									var resp struct {
										Success bool          `json:"success"`
										Error   string        `json:"error"`
										Keys    []localSSHKey `json:"keys"`
									}
									err := a.Client.Get("/api/servers/local-ssh-keys", &resp)
									if err != nil {
										a.postError(err)
										return
									}
									if !resp.Success {
										a.schedule(func() { toast(resp.Error) })
										return
									}
									if len(resp.Keys) == 0 {
										a.schedule(func() { toast("~/.ssh 目录中未找到私钥") })
										return
									}
									a.schedule(func() {
										m.localKeys.Set(resp.Keys)
										m.selectedKey.Set(resp.Keys[0].Path)
										m.privateKey.Set(resp.Keys[0].Content)
										toast("已加载 ~/.ssh/" + resp.Keys[0].Name)
									})
								}()
							})
							dlgDefaultButton("点击上传私钥文件", func() {
								go func() {
									paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: "选择私钥文件"})
									if err != nil || len(paths) == 0 {
										return
									}
									raw, rerr := os.ReadFile(paths[0])
									if rerr != nil {
										a.postError(rerr)
										return
									}
									a.schedule(func() {
										m.privateKey.Set(string(raw))
										toast("私钥已加载")
									})
								}()
							})
						})
						ui.Show(func() bool { return len(m.localKeys.Get()) > 1 }, func() {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(10), s.Radius(8),
								s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSidebar))).Children(func() {
								ui.Row().Style(s.Of(s.Width(s.Fill), s.Justify(s.SpaceBetween))).Children(func() {
									ui.Text("~/.ssh 私钥").Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colText)))
									ui.Textf("共 %d 个", ui.NewMemoFunc(func() int { return len(m.localKeys.Get()) }, nil)).Style(subtleSt)
								})
								ui.For(m.localKeys, func(k localSSHKey) string { return k.Path }, func(k localSSHKey) {
									ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(6, 8), s.Radius(6), s.Gap(8),
										s.Align(s.Center), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
											if m.selectedKey.Get() == k.Path {
												return s.Of(s.Background(colAccentSoft), s.BorderWidth(1), s.BorderColor(colAccent))
											}
											return s.Of(s.BorderWidth(1), s.BorderColor(colBorder))
										}))).OnClick(func() {
										m.selectedKey.Set(k.Path)
										m.privateKey.Set(k.Content)
									}).Children(func() {
										icon("key", 14, colTextMuted)
										ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0))).Children(func() {
											ui.Text(k.Name).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
											ui.Text("~/.ssh/" + k.Name).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted)))
										})
										ui.Show(func() bool { return m.selectedKey.Get() == k.Path }, func() {
											dlgTag("当前", colAccentHover, colAccentSoft)
										})
									})
								})
							})
						})
					})
				})
			})
		})
		formFooter(func() {
			dlgDefaultButton("取消", func() { a.ServerDialog.Set(false) })
			dlgPrimaryButton("确定", func() {
				nm := strings.TrimSpace(m.name.Peek())
				hp := strings.TrimSpace(m.host.Peek())
				if nm == "" {
					toast("请输入服务器名称")
					return
				}
				if hp == "" {
					toast("请输入IP地址")
					return
				}
				if m.serverType.Peek() == "ssh" && m.authMethod.Peek() == "key" && m.editingID.Peek() == 0 && strings.TrimSpace(m.privateKey.Peek()) == "" {
					toast("请填写私钥")
					return
				}
				p, _ := strconv.Atoi(m.port.Peek())
				if p < 1 || p > 65535 {
					toast("端口应在 1 到 65535 之间")
					return
				}
				if strings.TrimSpace(m.username.Peek()) == "" {
					toast("请输入用户名")
					return
				}
				gid, _ := strconv.ParseInt(m.groupID.Peek(), 10, 64)
				payload := map[string]any{
					"name": nm, "host": hp, "port": p,
					"username": m.username.Peek(), "password": m.password.Peek(),
					"private_key": m.privateKey.Peek(), "auth_method": m.authMethod.Peek(),
					"type": m.serverType.Peek(), "group_id": gid,
				}
				method, path := "POST", "/api/servers"
				msg := "服务器添加成功"
				if m.editingID.Peek() > 0 {
					method, path, payload["id"] = "PUT", "/api/servers", m.editingID.Peek()
					msg = "服务器更新成功"
				}
				go func() {
					err := a.Client.Call(method, path, payload, nil)
					a.postError(err)
					if err == nil {
						a.refreshServers()
						a.autoGitPush()
						a.schedule(func() {
							a.ServerDialog.Set(false)
							toast(msg)
						})
					}
				}()
			})
		})
	})
}

// groupFormModel 分组表单模型。
type groupFormModel struct {
	name     *ui.Signal[string]
	parentID *ui.Signal[string]
	editing  *ui.Signal[int64]
}

func newGroupFormModel() *groupFormModel {
	return &groupFormModel{
		name:     ui.NewSignal(""),
		parentID: ui.NewSignal("0"),
		editing:  ui.NewSignal(int64(0)),
	}
}

func (m *groupFormModel) fill(a *App, id int64) {
	m.editing.Set(id)
	nameVal, parent := "", int64(0)
	for _, g := range a.Groups.Peek() {
		if g.ID == id {
			nameVal, parent = g.Name, g.ParentID
			break
		}
	}
	m.name.Set(nameVal)
	m.parentID.Set(strconv.FormatInt(parent, 10))
}

func groupNameField(name *ui.Signal[string], limit int) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(4))).Children(func() {
			ui.Text("分组名称").Style(labelSt)
			ui.Text("*").Style(s.TextColor(colDangerText))
			if limit > 0 {
				ui.Spacer()
				ui.Text(func() string { return strconv.Itoa(utf8.RuneCountInString(name.Get())) + " / " + strconv.Itoa(limit) }).Style(subtleSt)
			}
		})
		if limit > 0 {
			ui.TextInput(name).Placeholder("如：运维").MaxLength(limit).Style(inputSt)
		} else {
			ui.TextInput(name).Placeholder("请输入分组名称").Style(inputSt)
		}
	})
}

func groupForm(a *App, m *groupFormModel) {
	dialogWithClose(a.GroupDialog, func(panel ui.Element) {
		id := m.editing.Peek()
		title := "添加分组"
		if id > 0 {
			title = "编辑分组"
		}
		panel.Style(s.Of(dialogSt, s.Width(440), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(92)), s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(dialogHeaderSt).Children(func() { ui.Text(title).Style(titleSt) })
		ui.Column().Style(s.Of(dialogBodySt, s.Gap(16))).Children(func() {
			groupNameField(m.name, 0)
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
				ui.Text("父分组").Style(labelSt)
				opts := []string{"0"}
				labels := []string{"无（顶级分组）"}
				for _, g := range a.Groups.Peek() {
					if g.ID == id || g.ParentID > 0 {
						continue
					}
					opts = append(opts, strconv.FormatInt(g.ID, 10))
					labels = append(labels, g.Name)
				}
				dlgSelect(m.parentID, opts, labels, 0)
			})
		})
		formFooter(func() {
			dlgDefaultButton("取消", func() { a.GroupDialog.Set(false) })
			dlgPrimaryButton("确定", func() {
				nm := strings.TrimSpace(m.name.Peek())
				if nm == "" {
					toast("请输入分组名称")
					return
				}
				p, _ := strconv.ParseInt(m.parentID.Peek(), 10, 64)
				payload := map[string]any{"name": nm, "parent_id": p}
				method, path := "POST", "/api/groups"
				if m.editing.Peek() > 0 {
					method, path, payload["id"] = "PUT", "/api/groups", m.editing.Peek()
				}
				go func() {
					err := a.Client.Call(method, path, payload, nil)
					a.postError(err)
					if err != nil {
						return
					}
					a.schedule(func() {
						// 本地编辑保留原编号，刷新后重新记录分组层级。
						if method == "PUT" {
							a.selectedGroupPath = nil
						}
						a.refreshGroups()
					})

					a.refreshServers()
					a.autoGitPush()
					a.schedule(func() {
						a.GroupDialog.Set(false)
						toast("保存成功")
					})
				}()
			})
		})
	})
}
