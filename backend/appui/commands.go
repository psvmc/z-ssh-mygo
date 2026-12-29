package appui

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const commandPath = "/api/quick-commands"
const commandGroups = "/api/quick-command-groups"

const (
	maxQuickGroupName   = 10
	maxQuickCommandName = 30
)

// qcLinkButton 参考 el-button link：无边框、无底色、主色/危险色文字。
func qcLinkButton(label string, color s.Color, onClick func()) ui.Element {
	hover := ui.NewSignal(false)
	return ui.Button(label).Style(s.Of(s.Background(s.Transparent), s.BorderWidth(0), s.Height(24),
		s.Padding(0, 6), s.FontSize(12), s.Radius(5), s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if hover.Get() {
				return s.Of(s.TextColor(color), s.Background(colMuted))
			}
			return s.Of(s.TextColor(color), s.Background(s.Transparent))
		}))).OnHover(hover.Set).OnClick(onClick)
}

// qcPanel 参考 .quick-cmd-groups / .quick-cmd-main：10 圆角、1px 边框的面板。
// 由父行 s.Align(s.Stretch) 拉伸到整高。
func qcPanel(bg s.Color, extra ...s.Attr) ui.Element {
	attrs := []s.Attr{s.Height(s.Fill), s.MinHeight(0), s.Radius(10), s.Overflow(s.Clip),
		s.Background(bg), s.BorderWidth(1), s.BorderColor(colBorder)}
	attrs = append(attrs, extra...)
	return ui.Column().Style(s.Of(attrs...))
}

// qcPanelHead 面板头：13px 半粗标题 + 右侧操作。
func qcPanelHead(title string, actions func()) ui.Element {
	return ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Align(s.Center),
		s.Justify(s.SpaceBetween), s.Shrink(0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).
		Children(func() {
			ui.Text(title).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
			if actions != nil {
				actions()
			}
		})
}

// qcField 参考 el-form-item（label-width 72px）：左侧 72px 标签，右侧输入控件。
func qcField(label string, required bool, content func()) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Start))).Children(func() {
		ui.Row().Style(s.Of(s.Width(72), s.Height(36), s.Align(s.Center), s.Justify(s.End), s.Shrink(0), s.Gap(3))).Children(func() {
			if required {
				ui.Text("*").Style(s.Of(s.FontSize(13), s.TextColor(colDangerText)))
			}
			ui.Text(label).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(content)
	})
}

// qcInputStyle 参考 el-input：32 高、白底、1px 边框、8 圆角。
func qcInputStyle() s.Attr {
	return s.Of(s.Width(s.Fill), s.MinWidth(0), s.Height(32), s.Padding(0, 10), s.Radius(8),
		s.FontSize(13), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))
}

// qcIconAction 悬停时才显示的小图标按钮（编辑/删除分组）。
func qcIconAction(iconName, label string, color s.Color, onClick func()) ui.Element {
	hover := ui.NewSignal(false)
	return ui.Box().Label(label).Tooltip(label).Style(s.Of(s.Width(22), s.Height(22), s.Radius(4), s.Align(s.Center),
		s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
			if hover.Get() {
				return s.Of(s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))
			}
			return s.Background(s.Transparent)
		}))).OnHover(hover.Set).OnClick(onClick).Children(func() {
		icon(iconName, 13, color)
	})
}

// quickCommandDialog 复刻 QuickCommandDialog.vue：左侧分组（名称、数量、悬停显示编辑/删除），
// 右侧指令列表（拖拽手柄排序、双击/点击「执行」、编辑、删除）。
func quickCommandDialog(a *App) {
	selected := ui.NewSignal(int64(0))
	groups := ui.NewSignalFunc([]quickGroupItem{}, nil)
	cmds := ui.NewSignalFunc([]quickCommandItem{}, nil)
	loading := ui.NewSignal(true)
	busy := ui.NewSignal(false)

	// 编辑状态（分组表单与指令表单共用）
	editingCmd := ui.NewSignal(int64(0))
	editingGroup := ui.NewSignal(false)
	formName := ui.NewSignal("")
	formCmd := ui.NewSignal("")
	formGroup := ui.NewSignal("")
	groupFormOpen := ui.NewSignal(false)
	cmdFormOpen := ui.NewSignal(false)

	load := func() {
		go func() {
			var g struct{ Data []quickGroupItem }
			var c struct{ Data []quickCommandItem }
			err := a.Client.Get(commandGroups, &g)
			if err == nil {
				err = a.Client.Get(commandPath, &c)
			}
			a.schedule(func() {
				loading.Set(false)
				if err != nil {
					toastError(err)
					return
				}
				groups.Set(g.Data)
				cmds.Set(c.Data)
				valid := false
				for _, item := range g.Data {
					if item.ID == selected.Peek() {
						valid = true
						break
					}
				}
				if !valid {
					if len(g.Data) > 0 {
						selected.Set(g.Data[0].ID)
					} else {
						selected.Set(0)
					}
				}
			})
		}()
	}
	save := func(method, path string, value any, closeOpen *ui.Signal[bool], after func()) {
		if busy.Peek() {
			return
		}
		busy.Set(true)
		go func() {
			var resp map[string]any
			err := a.Client.Call(method, path, value, &resp)
			a.schedule(func() {
				busy.Set(false)
				if err != nil {
					toastError(err)
					return
				}
				if closeOpen != nil {
					closeOpen.Set(false)
				}
				// 新增分组后自动选中新建的分组（参考 data.data.id）
				if path == commandGroups && method == "POST" && resp != nil {
					if data, ok := resp["data"].(map[string]any); ok {
						if id := MapString(data, "id"); id != "" {
							if n, e := strconv.ParseInt(id, 10, 64); e == nil && n > 0 {
								selected.Set(n)
							}
						}
					}
				}
				if after != nil {
					after()
				}
				load()
			})
		}()
	}
	openGroupForm := func(g *quickGroupItem) {
		if g == nil {
			editingCmd.Set(0)
			formName.Set("")
		} else {
			editingCmd.Set(g.ID)
			formName.Set(g.Name)
		}
		editingGroup.Set(true)
		groupFormOpen.Set(true)
	}
	saveGroup := func() {
		name := strings.TrimSpace(formName.Peek())
		if name == "" {
			toast("请填写分组名称")
			return
		}
		if utf8.RuneCountInString(name) > maxQuickGroupName {
			toast("分组名称不能超过10个字")
			return
		}
		id := editingCmd.Peek()
		if id > 0 {
			save("PUT", commandGroups, quickGroupItem{ID: id, Name: name}, groupFormOpen, nil)
		} else {
			save("POST", commandGroups, quickGroupItem{Name: name}, groupFormOpen, nil)
		}
	}
	deleteGroup := func(g quickGroupItem) {
		count := 0
		for _, c := range cmds.Peek() {
			if c.GroupID == g.ID {
				count++
			}
		}
		tip := "确定删除分组「" + g.Name + "」？"
		if count > 0 {
			tip = "确定删除分组「" + g.Name + "」？该分组下的 " + strconv.Itoa(count) + " 条指令将一并删除。"
		}
		confirmDialog(ui.NewSignal(true), "删除分组", tip, "删除", func() {
			save("DELETE", commandGroups+"?id="+strconv.FormatInt(g.ID, 10), nil, nil, nil)
		})
	}
	openCommandForm := func(v *quickCommandItem) {
		groupID := selected.Peek()
		if v != nil {
			groupID = v.GroupID
		}
		if groupID <= 0 {
			toast("请先选择或添加分组")
			return
		}
		if v != nil {
			editingCmd.Set(v.ID)
			formName.Set(v.Name)
			formCmd.Set(v.Command)
		} else {
			editingCmd.Set(0)
			formName.Set("")
			formCmd.Set("")
		}
		formGroup.Set(strconv.FormatInt(groupID, 10))
		editingGroup.Set(false)
		cmdFormOpen.Set(true)
	}
	saveCommand := func() {
		name := strings.TrimSpace(formName.Peek())
		command := strings.TrimSpace(formCmd.Peek())
		groupID, _ := strconv.ParseInt(formGroup.Peek(), 10, 64)
		if groupID <= 0 || name == "" || command == "" {
			toast("请填写分组、名称和命令")
			return
		}
		if utf8.RuneCountInString(name) > maxQuickCommandName {
			toast("指令名称不能超过30个字")
			return
		}
		id := editingCmd.Peek()
		after := func() { selected.Set(groupID) }
		if id > 0 {
			save("PUT", commandPath, quickCommandItem{ID: id, GroupID: groupID, Name: name, Command: command}, cmdFormOpen, after)
		} else {
			save("POST", commandPath, quickCommandItem{GroupID: groupID, Name: name, Command: command}, cmdFormOpen, after)
		}
	}
	deleteCommand := func(v quickCommandItem) {
		confirmDialog(ui.NewSignal(true), "删除常用指令", "确定删除「"+v.Name+"」？", "删除", func() {
			save("DELETE", commandPath+"?id="+strconv.FormatInt(v.ID, 10), nil, nil, nil)
		})
	}
	run := func(v quickCommandItem) {
		if v.Command == "" {
			return
		}
		target := a.quickTarget
		if target == nil || target.SessionID == "" {
			toast("会话未连接")
			return
		}
		target.runCommand(v.Command)
		a.QuickCmdDialog.Set(false)
	}
	filtered := func() []quickCommandItem {
		gid := selected.Peek()
		if gid <= 0 {
			return nil
		}
		out := make([]quickCommandItem, 0)
		for _, v := range cmds.Peek() {
			if v.GroupID == gid {
				out = append(out, v)
			}
		}
		slices.SortStableFunc(out, func(a, b quickCommandItem) int {
			if a.SortOrder != b.SortOrder {
				if a.SortOrder < b.SortOrder {
					return -1
				}
				return 1
			}
			switch {
			case a.ID < b.ID:
				return -1
			case a.ID > b.ID:
				return 1
			}
			return 0
		})
		return out
	}
	reorder := func(fromID, targetID int64, after bool) {
		gid := selected.Peek()
		if gid <= 0 || fromID == targetID {
			return
		}
		list := filtered()
		order := make([]int64, 0, len(list))
		for _, v := range list {
			order = append(order, v.ID)
		}
		fromIdx := slices.Index(order, fromID)
		toIdx := slices.Index(order, targetID)
		if fromIdx < 0 || toIdx < 0 {
			return
		}
		if after {
			toIdx++
		}
		removed := slices.Delete(slices.Clone(order), fromIdx, fromIdx+1)
		if fromIdx < toIdx {
			toIdx--
		}
		if toIdx < 0 {
			toIdx = 0
		}
		if toIdx > len(removed) {
			toIdx = len(removed)
		}
		next := slices.Insert(removed, toIdx, fromID)
		// 乐观更新本地排序，避免拖拽后闪烁
		updated := slices.Clone(cmds.Peek())
		for i, id := range next {
			for j := range updated {
				if updated[j].ID == id {
					updated[j].SortOrder = i
					break
				}
			}
		}
		cmds.Set(updated)
		go func() {
			err := a.Client.Post(commandPath+"/reorder", map[string]any{"group_id": gid, "ids": next}, nil)
			a.schedule(func() {
				if err != nil {
					toast("保存排序失败: " + err.Error())
				}
				load()
			})
		}()
	}

	dialogFrameContract(dialogFrameOpts{
		open: a.QuickCmdDialog, title: "常用指令", width: pctW(96), height: 92,
		stretchBody: true, bodyPad: 16,
		body: func() {
			openLoad(load)
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(12), s.Align(s.Stretch))).Children(func() {
				// 左：分组面板（200px，sidebar 底）
				qcPanel(colSidebar, s.Width(200), s.Shrink(0)).Children(func() {
					qcPanelHead("分组", func() {
						qcLinkButton("＋ 添加", colAccent, func() { openGroupForm(nil) })
					})
					ui.Dynamic(func() {
						if loading.Get() {
							return
						}
						list := groups.Get()
						if len(list) == 0 {
							dlgEmpty("暂无分组")
							return
						}
						ui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill), s.Padding(8))).Children(func() {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
								for _, g := range list {
									g := g
									hover := ui.NewSignal(false)
									count := 0
									for _, c := range cmds.Get() {
										if c.GroupID == g.ID {
											count++
										}
									}
									active := func() bool { return selected.Get() == g.ID }
									ui.Row().Style(s.Of(s.Width(s.Fill), s.MinHeight(36), s.Padding(8, 10), s.Gap(6),
										s.Align(s.Center), s.Radius(8), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
											if active() || hover.Get() {
												return s.Background(colAccentSoft)
											}
											return s.Background(s.Transparent)
										}))).OnHover(hover.Set).OnClick(func() { selected.Set(g.ID) }).Children(func() {
										ui.Text(g.Name).Style(s.Of(s.FontSize(13), s.Grow(1), s.MinWidth(0), s.SingleLine(true),
											s.Dynamic(func() s.Attr {
												if active() {
													return s.Of(s.TextColor(colAccentHover), s.FontWeight(s.Semibold))
												}
												return s.TextColor(colText)
											})))
										ui.Dynamic(func() {
											if hover.Get() || active() {
												ui.Row().Style(s.Of(s.Gap(2), s.Align(s.Center), s.Shrink(0))).Children(func() {
													qcIconAction("edit", "编辑分组", colTextMuted, func() { openGroupForm(&g) })
													qcIconAction("delete", "删除分组", colDangerText, func() { deleteGroup(g) })
												})
												return
											}
											ui.Text(strconv.Itoa(count)).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.Shrink(0)))
										})
									})
								}
							})
						})
					})
				})
				// 右：指令面板（白底）
				qcPanel(colSurface, s.Grow(1), s.MinWidth(0)).Children(func() {
					// 工具条：左侧提示 + 右侧「添加指令」
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 12, 0, 12), s.Gap(12), s.Align(s.Center),
						s.Justify(s.SpaceBetween), s.Shrink(0))).Children(func() {
						ui.Text("双击或点击执行可在终端中运行，拖拽左侧手柄可调整顺序").
							Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true))).
							Tooltip("双击或点击执行可在终端中运行，拖拽左侧手柄可调整顺序")
						dlgPrimaryButton("＋ 添加指令", func() { openCommandForm(nil) }).Disabled(func() bool {
							return selected.Get() <= 0
						})
					})
					ui.Dynamic(func() {
						if loading.Get() {
							return
						}
						gid := selected.Get()
						if gid <= 0 {
							dlgEmpty("请先添加分组")
							return
						}
						list := filtered()
						if len(list) == 0 {
							dlgEmpty("当前分组暂无指令")
							return
						}
						ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(4, 12, 12, 12))).Children(func() {
							ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
								for _, v := range list {
									v := v
									hover := ui.NewSignal(false)
									dropBefore, dropAfter := ui.NewSignal(false), ui.NewSignal(false)
									var row ui.Element
									row = ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Align(s.Center),
										s.Radius(8), s.BorderWidth(1), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
											switch {
											case dropBefore.Get():
												return s.Of(s.Background(colAccentSoft), s.BorderColor(colAccent),
													s.BorderWidth(2, 1, 1, 1))
											case dropAfter.Get():
												return s.Of(s.Background(colAccentSoft), s.BorderColor(colAccent),
													s.BorderWidth(1, 1, 2, 1))
											case hover.Get():
												return s.Of(s.Background(colAccentSoft), s.BorderColor(colAccent))
											}
											return s.Of(s.Background(colSurface), s.BorderColor(colBorder))
										}))).OnHover(hover.Set).OnDrop(func(src quickCommandItem, _ ui.Point) {
										after := dropAfter.Peek()
										dropBefore.Set(false)
										dropAfter.Set(false)
										hover.Set(false)
										if src.ID != v.ID {
											reorder(src.ID, v.ID, after)
										}
									}).OnDragOver(func(src quickCommandItem, over bool) {
										if !over {
											dropBefore.Set(false)
											dropAfter.Set(false)
										}
									}).OnDragMove(func(src quickCommandItem, at ui.Point) {
										if src.ID == v.ID {
											return
										}
										b := row.Bounds()
										mid := b.Y + b.H/2
										dropBefore.Set(at.Y < mid)
										dropAfter.Set(at.Y >= mid)
									}).OnPointer(func(e ui.PointerEvent) {
										if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
											run(v)
										}
									})
									row.Children(func() {
										// 拖拽手柄（参考 .quick-cmd-item-drag：20px、ns-resize 光标）
										ui.Box().Style(s.Of(s.Width(20), s.Height(28), s.Shrink(0), s.Align(s.Center),
											s.Justify(s.Center), s.Cursor(s.CursorResizeNS))).Tooltip("拖拽排序").
											Drag(v).Children(func() { icon("rank", 15, colTextMuted) })
										ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
											ui.Text(v.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText), s.SingleLine(true)))
											ui.Text(v.Command).Style(s.Of(monoSt, s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true))).
												Tooltip(v.Command)
										})
										qcLinkButton("执行", colAccentHover, func() { run(v) })
										qcLinkButton("编辑", colAccentHover, func() { openCommandForm(&v) })
										qcLinkButton("删除", colDangerText, func() { deleteCommand(v) })
									})
								}
							})
						})
					})
				})
			})
		},
		footer: func() {
			dlgPrimaryButton("关闭", func() { a.QuickCmdDialog.Set(false) })
		},
	})

	// 分组表单（参考 QuickCommandGroupFormDialog.vue：420px 宽）
	dialogFrameContract(dialogFrameOpts{
		open: groupFormOpen, width: pxW(420), height: 0, bodyPad: 20,
		header: func() {
			ui.Text(func() string {
				if editingCmd.Get() > 0 {
					return "编辑分组"
				}
				return "添加分组"
			}).Style(titleSt)
		},
		body: func() {
			qcField("名称", true, func() {
				ui.TextInput(formName).Placeholder("如：运维").MaxLength(maxQuickGroupName).Style(qcInputStyle())
				ui.Text(func() string {
					return fmt.Sprintf("%d / %d", utf8.RuneCountInString(formName.Get()), maxQuickGroupName)
				}).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.TextAlign(s.End), s.Width(s.Fill)))
			})
		},
		footer: func() {
			dlgDefaultButton("取消", func() { groupFormOpen.Set(false) })
			dlgPrimaryButton("保存", saveGroup).Disabled(busy.Get)
		},
	})

	// 指令表单（参考 QuickCommandFormDialog.vue：60% 宽）
	dialogFrameContract(dialogFrameOpts{
		open: cmdFormOpen, width: pctW(60), height: 0, bodyPad: 20,
		header: func() {
			ui.Text(func() string {
				if editingCmd.Get() > 0 {
					return "编辑常用指令"
				}
				return "添加常用指令"
			}).Style(titleSt)
		},
		body: func() {
			qcField("分组", true, func() {
				ui.Dynamic(func() {
					options, labels := quickGroupOptions(groups.Get())
					dlgSelect(formGroup, options, labels, 0)
				})
			})
			qcField("名称", true, func() {
				ui.TextInput(formName).Placeholder("如：查磁盘").MaxLength(maxQuickCommandName).Style(qcInputStyle())
			})
			qcField("命令", true, func() {
				ui.TextArea(formCmd).Placeholder("如：df -h").Lines(4, 4).
					Style(s.Of(qcInputStyle(), s.Height(0), s.MinHeight(96), s.Padding(8, 10)))
			})
		},
		footer: func() {
			dlgDefaultButton("取消", func() { cmdFormOpen.Set(false) })
			dlgPrimaryButton("保存", saveCommand).Disabled(busy.Get)
		},
	})
}

// quickGroupOptions 把分组列表转为下拉选项（值为 ID 字符串）。
func quickGroupOptions(list []quickGroupItem) ([]string, []string) {
	options := make([]string, 0, len(list))
	labels := make([]string, 0, len(list))
	for _, g := range list {
		options = append(options, strconv.FormatInt(g.ID, 10))
		labels = append(labels, g.Name)
	}
	return options, labels
}
