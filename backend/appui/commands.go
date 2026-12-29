package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strconv"
)

const commandPath = "/api/quick-commands"
const commandGroups = "/api/quick-command-groups"

func quickCommandDialog(a *App) {
	selected := ui.NewSignal(int64(0))
	dialogFrame(a.QuickCmdDialog, "常用指令", pctW(80), 90, func() {
		target := a.quickTarget
		groups := ui.NewSignalFunc([]quickGroupItem{}, nil)
		cmds := ui.NewSignalFunc([]quickCommandItem{}, nil)
		load := func() {
			var g struct{ Data []quickGroupItem }
			var c struct{ Data []quickCommandItem }
			if err := a.Client.Get(commandGroups, &g); err != nil {
				a.postError(err)
				return
			}
			if err := a.Client.Get(commandPath, &c); err != nil {
				a.postError(err)
				return
			}
			a.schedule(func() {
				groups.Set(g.Data)
				cmds.Set(c.Data)
				for _, item := range g.Data {
					if item.ID == selected.Peek() {
						return
					}
				}
				if len(g.Data) > 0 {
					selected.Set(g.Data[0].ID)
				} else {
					selected.Set(0)
				}
			})
		}
		go load()
		busy := ui.NewSignal(false)
		save := func(method, path string, value any, open *ui.Signal[bool]) {
			if busy.Peek() {
				return
			}
			busy.Set(true)
			go func() {
				var result struct{ Data quickGroupItem }
				err := a.Client.Call(method, path, value, &result)
				a.schedule(func() {
					busy.Set(false)
					if err != nil {
						toastError(err)
						return
					}
					if open != nil {
						open.Set(false)
					}
					if path == commandGroups && result.Data.ID > 0 {
						selected.Set(result.Data.ID)
					}
					go load()
				})
			}()
		}
		form := ui.NewSignal(false)
		groupForm := ui.NewSignal(false)
		name, cmd := ui.NewSignal(""), ui.NewSignal("")
		var editing int64
		edit := func(group bool, id int64, label, content string) {
			editing = id
			name.Set(label)
			cmd.Set(content)
			if group {
				groupForm.Set(true)
			} else {
				form.Set(true)
			}
		}
		for _, group := range []bool{true, false} {
			open, path, kind := form, commandPath, "指令"
			if group {
				open, path, kind = groupForm, commandGroups, "分组"
			}
			dialogFrameContract(dialogFrameOpts{open: open, width: pxW(510), header: func() {
				title := "添加"
				if editing > 0 {
					title = "编辑"
				}
				ui.Text(title + kind).Style(titleSt)
			}, body: func() {
				formRow("名称", func() { ui.TextInput(name).Style(inputSt) })
				if !group {
					formRow("命令", func() { ui.TextArea(cmd).Style(s.Of(s.Width(s.Fill), s.Height(130))) })
				}
			}, footer: func() {
				dlgDefaultButton("取消", func() { open.Set(false) })
				dlgPrimaryButton("保存", func() {
					method := "POST"
					if editing > 0 {
						method = "PUT"
					}
					if group {
						save(method, path, quickGroupItem{ID: editing, Name: name.Peek()}, open)
					} else {
						save(method, path, quickCommandItem{ID: editing, Name: name.Peek(), GroupID: selected.Peek(), Command: cmd.Peek()}, open)
					}
				})
			}})
		}
		remove := func(path string, id int64, label string) {
			msg := "确定删除「" + label + "」吗？"
			if path == commandGroups {
				msg += "该分组下的指令将一并删除。"
			}
			confirmDialog(ui.NewSignal(true), "确认删除", msg, "删除", func() { save("DELETE", path+"?id="+strconv.FormatInt(id, 10), nil, nil) })
		}
		run := func(v quickCommandItem) {
			if target == nil || target.SessionID == "" {
				toast("会话未连接")
				return
			}
			target.runCommand(v.Command)
			a.QuickCmdDialog.Set(false)
		}
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(14))).Children(func() {
			ui.Column().Style(s.Of(s.Width(210), s.Height(s.Fill), s.Background(colSidebar), s.Radius(8), s.Padding(10), s.Gap(6))).Children(func() {
				dlgToolbar(func() {
					ui.Text("分组").Style(h2St)
					ui.Spacer()
					dlgSuccessButton("+ 添加", func() { edit(true, 0, "", "") })
				})
				ui.ScrollView().Style(s.Of(s.Grow(1), s.Width(s.Fill))).Children(func() {
					ui.Dynamic(func() {
						for _, g := range groups.Get() {
							bg := colSidebar
							if selected.Get() == g.ID {
								bg = colAccentSoft
							}
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(36), s.Align(s.Center), s.Padding(0, 6), s.Background(bg), s.Radius(6))).OnClick(func() { selected.Set(g.ID) }).Children(func() {
								ui.Text(g.Name).Style(s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(colText)))
								ui.MenuButton("•••", func(m *ui.Menu) {
									m.Item("编辑").OnClick(func() { edit(true, g.ID, g.Name, "") })
									m.Item("删除").OnClick(func() { remove(commandGroups, g.ID, g.Name) })
								})
							})
						}
					})
				})
			})
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Height(s.Fill))).Children(func() {
				dlgToolbar(func() {
					ui.Text("双击或点击执行可在终端中运行，拖拽左侧手柄可调整顺序").Style(subtleSt)
					ui.Spacer()
					dlgSuccessButton("+ 添加指令", func() {
						if selected.Peek() == 0 {
							toast("请先添加分组")
							return
						}
						edit(false, 0, "", "")
					})
				})
				dlgTableWrap(func() {
					ui.Dynamic(func() {
						gid := selected.Get()
						var list []quickCommandItem
						var ids []int64
						for _, v := range cmds.Get() {
							if v.GroupID == gid {
								list = append(list, v)
								ids = append(ids, v.ID)
							}
						}
						if gid == 0 {
							dlgEmpty("请先添加分组")
							return
						}
						if len(list) == 0 {
							dlgEmpty("暂无常用指令")
							return
						}
						ui.Table(list, func(v quickCommandItem) int64 { return v.ID }, []ui.TableColumn{{Title: "", Width: 42}, {Title: "名称", Width: 160}, {Title: "命令", MinWidth: 150}, {Title: "操作", Width: 192}}, func(v quickCommandItem, col int) {
							switch col {
							case 0:
								ui.Text("☰").Style(subtleSt).Drag(v).OnDrop(func(src quickCommandItem, _ ui.Point) {
									i, j := slices.Index(ids, src.ID), slices.Index(ids, v.ID)
									if i < 0 || i == j {
										return
									}
									order := slices.Delete(slices.Clone(ids), i, i+1)
									order = slices.Insert(order, j, src.ID)
									save("POST", commandPath+"/reorder", map[string]any{"group_id": gid, "ids": order}, nil)
								})
							case 1:
								ui.Text(v.Name).Style(s.SingleLine(true))
							case 2:
								ui.Text(v.Command).Style(s.SingleLine(true)).Tooltip(v.Command)
							case 3:
								ui.Row().Style(s.Gap(5)).Children(func() {
									toolButton("执行", func() { run(v) })
									toolButton("编辑", func() { edit(false, v.ID, v.Name, v.Command) })
									toolButton("删除", func() { remove(commandPath, v.ID, v.Name) })
								})
							}
						}).OnActivate(run).Label("常用指令列表")
					})
				})
			})
		})
	}, func() { dlgDefaultButton("关闭", func() { a.QuickCmdDialog.Set(false) }) })
}
