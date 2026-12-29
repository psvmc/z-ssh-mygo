package appui

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strconv"
	"strings"
	"sync/atomic"
)

type fileTask struct {
	name     string
	status   *ui.Signal[string]
	finished *ui.Signal[bool]
	stop     atomic.Bool
}

func (t *TerminalTab) startTask(a *App, name string, paths []string, run func(string) error) {
	task := &fileTask{name: name, status: ui.NewSignal("准备中"), finished: ui.NewSignal(false)}
	t.Tasks.Set(append([]*fileTask{task}, t.Tasks.Peek()...))
	t.TaskOpen.Set(true)
	go func() {
		done := 0
		var failures []string
		for i, path := range paths {
			if task.stop.Load() {
				break
			}
			a.schedule(func() { task.status.Set(fmt.Sprintf("%d / %d  %s", i+1, len(paths), path)) })
			if err := run(path); err != nil {
				failures = append(failures, path+"  "+err.Error())
			} else {
				done++
			}
		}
		a.schedule(func() {
			result := fmt.Sprintf("完成 %d / %d", done, len(paths))
			if task.stop.Load() {
				result = "已停止 · " + result
			}
			if len(failures) > 0 {
				result += "\n" + strings.Join(failures, "\n")
			}
			task.status.Set(result)
			task.finished.Set(true)
			t.refreshFiles(a)
		})
	}()
}
func (t *TerminalTab) taskDialog() {
	dialogFrame(t.TaskOpen, "任务进度", pctW(96), 92, func() {
		ui.Dynamic(func() {
			if len(t.Tasks.Get()) == 0 {
				dlgEmpty("暂无进行中的任务")
				return
			}
			for _, task := range t.Tasks.Get() {
				dlgToolbar(func() {
					ui.Text(task.name).Style(h2St)
					ui.Text(task.status).Style(s.Of(s.Grow(1), s.MinWidth(0), s.TextColor(colTextMuted)))
					if !task.finished.Get() {
						toolButton("停止后续任务", func() { task.stop.Store(true) })
					}
				})
			}
		})
	}, func() {
		dlgDefaultButton("清除已完成", func() {
			var keep []*fileTask
			for _, task := range t.Tasks.Peek() {
				if !task.finished.Peek() {
					keep = append(keep, task)
				}
			}
			t.Tasks.Set(keep)
		})
		dlgPrimaryButton("关闭", func() { t.TaskOpen.Set(false) })
	})
}

func (t *TerminalTab) fileMenu(a *App, f FileItem) func(*ui.Menu) {
	return func(m *ui.Menu) {
		item := func(label string, fn func()) *ui.MenuItem {
			return m.Item(label).OnClick(func() { t.Selected.Set(f.Key()); fn() })
		}
		if f.IsDir {
			item("进入", func() { t.Path.Set(f.Path); t.refreshFiles(a) })
		} else {
			item("编辑", func() { t.fileAction(a, "edit") })
		}
		item("复制路径", func() { ui.Current().WriteClipboard(f.Path) })
		item("创建副本", func() { t.fileAction(a, "copy") })
		item("重命名", func() { t.openFileDialog(a, "rename") })
		item("修改权限", func() { t.openFileDialog(a, "chmod") })
		item("创建软链接", func() { t.openFileDialog(a, "symlink") })
		m.Separator()
		item("压缩为 ZIP", func() { t.fileAction(a, "zip") })
		item("压缩为 tar.gz", func() { t.fileAction(a, "tar.gz") })
		if !f.IsDir {
			item("解压", func() { t.fileAction(a, "extract") })
		}
		item("下载", func() { t.fileAction(a, "download") })
		item("删除", func() { t.openFileDialog(a, "delete") }).Danger()
	}
}

// batchDialog 批量删除 / 批量下载（复刻 BatchDeleteDialog / BatchDownloadDialog）：
// 全选工具栏 + 复选列表 + 底部按钮，确认时给出数量与前 8 项摘要。
func (t *TerminalTab) batchDialog(a *App, id string, panel ui.Element) {
	download := id == "file-batch-download"
	title := "批量删除"
	if download {
		title = "批量下载"
	}
	sid := t.SessionID
	list := sortFileItems(t.Files.Peek(), false)
	checked := ui.NewSignalFunc(map[string]bool{}, nil)
	busy := ui.NewSignal(false)
	selected := func() []FileItem {
		sel := checked.Peek()
		out := make([]FileItem, 0, len(list))
		for _, f := range list {
			if sel[f.Path] {
				out = append(out, f)
			}
		}
		return out
	}
	submit := func() {
		items := selected()
		if len(items) == 0 {
			toast("请至少选择一项")
			return
		}
		if sid == "" || sid != t.SessionID {
			toast("会话已断开")
			return
		}
		paths := make([]string, 0, len(items))
		for _, f := range items {
			paths = append(paths, f.Path)
		}
		if download {
			summary := confirmSummary("确定下载已选的", items)
			confirmDialog(ui.NewSignal(true), "确认批量下载", summary+"\n文件保存到下载目录下的「年月日-时分秒」子目录；文件夹将按原目录结构下载。", "下载", func() {
				t.dialogOpen.Set("")
				t.startTask(a, "下载", paths, func(path string) error {
					return a.Client.Get(withQuery("/api/ssh/download", map[string]string{"session_id": sid, "path": path, "open_folder": "0"}), nil)
				})
			})
			return
		}
		summary := confirmSummary("确定删除已选的", items)
		confirmDialog(ui.NewSignal(true), "确认批量删除", summary, "删除", func() {
			busy.Set(true)
			go func() {
				var resp struct {
					Message string   `json:"message"`
					Deleted int      `json:"deleted"`
					Failed  int      `json:"failed"`
					Errors  []string `json:"errors"`
				}
				err := a.Client.Post(withQuery("/api/ssh/delete-batch", map[string]string{"session_id": sid, "dir": t.Path.Peek()}),
					map[string]any{"paths": paths}, &resp)
				a.schedule(func() {
					busy.Set(false)
					t.refreshFiles(a)
					if err != nil {
						toastError(err)
						return
					}
					if resp.Failed > 0 {
						detail := strings.Join(resp.Errors[:min(3, len(resp.Errors))], "\n")
						toast(resp.Message + "，失败 " + strconv.Itoa(resp.Failed) + " 项\n" + detail)
						return
					}
					toast(resp.Message)
					t.dialogOpen.Set("")
				})
			}()
		})
	}
	toolDialogShell(panel, t, title, func() {
		if len(list) == 0 {
			dlgEmpty("当前目录为空")
			return
		}
		state := func() (bool, bool) {
			n := len(checked.Get())
			return len(list) > 0 && n == len(list), n > 0 && n < len(list)
		}
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(0, 0, 8, 0), s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer))).OnClick(func() {
				on, _ := state()
				if on {
					checked.Set(map[string]bool{})
					return
				}
				all := map[string]bool{}
				for _, f := range list {
					all[f.Path] = true
				}
				checked.Set(all)
			}).Children(func() {
				checkBoxBox(func() bool { on, _ := state(); return on }, func() bool { _, m := state(); return m })
				ui.Text(func() string { return fmt.Sprintf("全选（%d 项）", len(list)) }).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
			})
			ui.Text(func() string { return fmt.Sprintf("已选 %d 项", len(checked.Get())) }).Style(subtleSt)
		})
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
				for _, f := range list {
					f := f
					ui.Row().Style(s.Of(s.Width(s.Fill), s.MinHeight(38), s.Padding(8, 10), s.Gap(8), s.Align(s.Center),
						s.Radius(6), s.Cursor(s.CursorPointer), s.Background(s.Transparent))).OnClick(func() {
						next := map[string]bool{}
						for k, v := range checked.Peek() {
							next[k] = v
						}
						if next[f.Path] {
							delete(next, f.Path)
						} else {
							next[f.Path] = true
						}
						checked.Set(next)
					}).Children(func() {
						checkBoxBox(func() bool { return checked.Get()[f.Path] }, func() bool { return false })
						if f.IsDir {
							icon("folder-open", 15, colAccentHover)
						} else {
							icon("document", 15, colTextMuted)
						}
						nameColor := colText
						if f.IsDir {
							nameColor = colAccentHover
						}
						ui.Text(f.Name).Style(s.Of(s.FontSize(13), s.TextColor(nameColor), s.Grow(1), s.MinWidth(0), s.SingleLine(true))).Tooltip(f.Name)
						meta := formatSize(f.Size)
						if f.IsDir {
							meta = "文件夹"
						}
						ui.Text(meta).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.Shrink(0)))
					})
				}
			})
		})
		if download {
			ui.Text("文件保存到下载目录下的「年月日-时分秒」子目录；文件夹将按原目录结构下载。").
				Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.Shrink(0)))
		}
	}, func() {
		dlgDefaultButton("取消", func() { t.dialogOpen.Set("") })
		label, fn := "确认删除", submit
		var btn ui.Element
		if download {
			btn = dlgPrimaryButton("确认下载", fn)
			_ = label
		} else {
			btn = ui.Button("确认删除").Style(s.Of(s.Height(32), s.Padding(0, 14), s.FontSize(13), s.Radius(7),
				s.Background(colDangerText), s.TextColor(colAccentWhite), s.Cursor(s.CursorPointer))).OnClick(fn)
		}
		btn.Disabled(func() bool { return len(checked.Get()) == 0 || busy.Get() })
	})
}
