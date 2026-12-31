package appui

import (
	"context"
	"errors"
	"fmt"
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
	"z-ssh-mygo/backend/internal/terminal"
)

type taskProgress struct {
	processed, failed         int
	current                   string
	written, totalBytes, rate int64
	nested                    bool
}

type fileTask struct {
	name              string
	total             int
	progress          *ui.Signal[taskProgress]
	finished          *ui.Signal[bool]
	failures          []string
	stop              atomic.Bool
	cancel            atomic.Bool
	retry, openFolder func()
}

type fileTaskItem struct {
	path string
	run  func(string, terminal.TransferProgress) error
}

// 在后台准备任务列表，避免扫描大文件夹时阻塞主窗口。
func (t *TerminalTab) startTask(a *App, name string, prepare func() []fileTaskItem) {
	sid := t.SessionID
	task := &fileTask{name: name, progress: ui.NewSignal(taskProgress{}), finished: ui.NewSignal(false)}
	t.Tasks.Set(append([]*fileTask{task}, t.Tasks.Peek()...))
	t.TaskOpen.Set(true)
	go func() {
		items := prepare()
		var failedItems []fileTaskItem
		var dir string
		var dirErr error
		if name == "下载" {
			dir, dirErr = terminal.NewDownloadBatch()
		}
		a.schedule(func() { task.total = len(items) })
		processed := 0
		var failures []string
		for _, item := range items {
			if task.stop.Load() {
				break
			}
			p := taskProgress{processed: processed, failed: len(failures), current: item.path}
			initial := p
			a.schedule(func() { task.progress.Set(initial) })
			last := time.Now()
			var prev int64
			report := func(name string, written, total int64) error {
				if task.cancel.Load() {
					return context.Canceled
				}
				now := time.Now()
				if name != p.current {
					p.nested = name != item.path
					p.current = name
					prev = 0
					last = now
					p.rate = 0
				}
				elapsed := now.Sub(last)
				if elapsed < 250*time.Millisecond {
					return nil
				}
				p.written, p.totalBytes = written, total
				p.rate = int64(float64(written-prev) / elapsed.Seconds())
				prev, last = written, now
				snapshot := p
				a.schedule(func() { task.progress.Set(snapshot) })
				return nil
			}
			err := dirErr
			if err == nil {
				err = item.run(dir, report)
			}
			if errors.Is(err, context.Canceled) {
				break
			}
			if err != nil {
				failedItems = append(failedItems, item)
				failures = append(failures, item.path+"  "+err.Error())
			}
			processed++
		}
		a.schedule(func() {
			task.failures = failures
			if dir != "" && dirErr == nil {
				task.openFolder = func() {
					go func() { a.postError(a.Client.Post("/api/system/open-path", map[string]string{"path": dir}, nil)) }()
				}
			}
			if len(failedItems) > 0 {
				task.retry = func() {
					if t.SessionID != sid {
						toast("连接已变更，请重新选择文件")
						return
					}
					t.startTask(a, name, func() []fileTaskItem { return failedItems })
				}
			}
			task.progress.Set(taskProgress{processed: processed, failed: len(failures)})
			task.finished.Set(true)
			t.refreshFiles(a)
		})
	}()
}

func (p taskProgress) fraction(finished bool) float64 {
	completed := float64(p.processed)
	if !finished && !p.nested && p.totalBytes > 0 && p.written > 0 {
		return completed + min(0.99, float64(p.written)/float64(p.totalBytes))
	}
	return completed
}

func (task *fileTask) state(p taskProgress, finished bool) (string, buttonKind) {
	switch {
	case !finished && task.stop.Load():
		return "正在停止", btnWarning
	case !finished && p.current == "":
		return "准备中", btnDefault
	case !finished:
		return "进行中", btnInfo
	case p.processed < task.total:
		return "已停止", btnWarning
	case p.failed > 0 && p.failed == p.processed:
		return "失败", btnDanger
	case p.failed > 0:
		return "部分失败", btnDanger
	default:
		return "已完成", btnSuccess
	}
}

func taskCard(task *fileTask) {
	expanded := ui.NewSignal(false)
	stopping := ui.NewSignal(task.stop.Load())
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Shrink(0), s.Padding(14, 16), s.Gap(10), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(10))).Children(func() {
		ui.Dynamic(func() {
			p, finished := task.progress.Get(), task.finished.Get()
			requested := stopping.Get()
			label, kind := task.state(p, finished)
			palette := buttonColors[kind]
			glyph, tint, bg := iconUploadSVG, colAccentHover, colAccentSoft
			if task.name == "下载" {
				glyph, tint, bg = iconDownloadSVG, colInfoText, colInfoSoft
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(9))).Children(func() {
				ui.Box().Style(s.Width(28), s.Height(28), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Background(bg)).Children(func() { drawerGlyph(glyph, 16, tint) })
				ui.Text(task.name).Style(s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colText)))
				dlgTag(label, palette.text, palette.fill)
				ui.Spacer()
				if task.total > 0 {
					ui.Text(fmt.Sprintf("%d%%", int(100*p.fraction(finished)/float64(task.total)))).Style(s.FontWeight(s.Semibold), s.TextColor(colText), s.FontSize(14))
				}
				if !finished {
					ui.Spinner().Label("任务处理中").Style(s.TextColor(palette.text))
					if !requested {
						listButton("取消传输", btnDanger, func() { task.cancel.Store(true); task.stop.Store(true); stopping.Set(true) }).Tooltip("停止当前文件和后续任务")
					}
					if !requested && p.processed+1 < task.total {
						listButton("停止后续任务", btnWarning, func() { task.stop.Store(true); stopping.Set(true) }).Tooltip("当前项完成后停止")
					}
				}
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(6), s.Radius(3), s.Background(colBorder), s.Overflow(s.Clip))).Children(func() {
				segment := func(n float64, color s.Color) {
					if n > 0 {
						ui.Box().Style(s.Of(s.Width(s.Percent(100*float32(n)/float32(task.total))), s.Height(6), s.Background(color)))
					}
				}
				color := palette.text
				if finished {
					color = colAccent
				}
				segment(p.fraction(finished)-float64(p.failed), color)
				segment(float64(p.failed), colDangerText)
			})
			if !finished {
				if p.totalBytes > 0 {
					info := "当前文件  " + formatUpdateBytes(p.written) + " / " + formatUpdateBytes(p.totalBytes)
					if p.rate > 0 {
						seconds := (max(0, p.totalBytes-p.written) + p.rate - 1) / p.rate
						info += "    " + formatUpdateBytes(p.rate) + "/s    预计剩余 " + (time.Duration(seconds) * time.Second).String()
					}
					ui.Text(info).Style(subtleSt)
				}
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(12)).Children(func() {
					if task.total > 0 {
						ui.Text(fmt.Sprintf("已处理 %d / %d 项", p.processed, task.total)).Style(subtleSt, s.Shrink(0))
					}
					if p.current != "" {
						dir, name := path.Split(strings.ReplaceAll(p.current, "\\", "/"))
						ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Width(s.Auto), s.MinWidth(0), s.Grow(1))).Tooltip(p.current).Children(func() {
							ui.Text(name).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.MaxWidth(s.Percent(55)), s.SingleLine(true)))
							ui.Text(dir).Style(s.Of(subtleSt, s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
						})
					}
				})
				return
			}
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Center))).Children(func() {
				ui.Text(fmt.Sprintf("成功 %d 项", p.processed-p.failed)).Style(subtleSt)
				if p.processed < task.total {
					ui.Text(fmt.Sprintf("未处理 %d 项", task.total-p.processed)).Style(subtleSt)
				}
				if p.failed > 0 {
					ui.Text(fmt.Sprintf("失败 %d 项", p.failed)).Style(s.Of(s.FontSize(12), s.TextColor(colDangerText)))
					ui.Spacer()
					title := "查看失败详情"
					if expanded.Get() {
						title = "收起详情"
					}
					listButton(title, btnDanger, func() { expanded.Set(!expanded.Peek()) })
				}
			})
			if task.retry != nil || task.openFolder != nil {
				ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
					if task.retry != nil {
						listButton("重试失败项", btnInfo, task.retry)
					}
					if task.openFolder != nil {
						listButton("打开下载目录", btnDefault, task.openFolder)
					}
				})
			}
			if p.failed > 0 && expanded.Get() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(10), s.Background(colDangerSoft), s.Radius(7))).Children(func() {
					for _, message := range task.failures {
						ui.Text(message).Style(s.Of(s.Width(s.Fill), s.FontSize(12), s.TextColor(colDangerText)))
					}
				})
			}
		})
	})
}

func (t *TerminalTab) taskDialog() {
	dialogWithClose(t.TaskOpen, func(panel ui.Element) {
		panel.Label("文件任务窗口").Style(compactPanelStyle(640), s.MaxHeight(s.Percent(86)))
		ui.Row().Style(dialogHeaderSt, s.Justify(s.Start), s.Gap(10)).Children(func() {
			drawerGlyph(iconOperationSVG, 18, colAccentHover)
			ui.Text("任务").Style(titleSt)
			ui.Dynamic(func() {
				tasks := t.Tasks.Get()
				if len(tasks) == 0 {
					return
				}
				active, failed := 0, 0
				for _, task := range tasks {
					if !task.finished.Get() {
						active++
					} else if task.progress.Get().failed > 0 {
						failed++
					}
				}
				if active > 0 {
					dlgTag(fmt.Sprintf("%d 项进行中", active), colInfoText, colInfoSoft)
				}
				if failed > 0 {
					dlgTag(fmt.Sprintf("%d 项含失败记录", failed), colDangerText, colDangerSoft)
				}
				if done := len(tasks) - active - failed; done > 0 {
					dlgTag(fmt.Sprintf("%d 项已结束", done), colTextMuted, colMuted)
				}
			})
		})
		ui.Show(func() bool { return len(t.Tasks.Get()) == 0 }, func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(40, 16), s.Gap(9), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(48), s.Height(48), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Background(colAccentSoft)).Children(func() { drawerGlyph(iconFolderOpenSVG, 26, colAccentHover) })
				ui.Text("暂无文件任务").Style(titleSt)
				ui.Text("上传和批量下载的进度会显示在这里").Style(subtleSt)
			})
		}, func() {
			ui.Column().Style(dialogBodySt, s.Padding(14), s.Gap(10), s.Background(colSidebar)).Children(func() {
				ui.For(t.Tasks, func(task *fileTask) *fileTask { return task }, taskCard)
			})
			formFooter(func() {
				ui.Show(func() bool {
					for _, task := range t.Tasks.Get() {
						if !task.finished.Get() {
							return true
						}
					}
					return false
				}, func() {
					ui.Text("关闭窗口后任务仍会继续").Style(subtleSt, s.MinWidth(0), s.SingleLine(true))
				})
				ui.Spacer()
				dlgDefaultButton("清除已完成", func() {
					var keep []*fileTask
					for _, task := range t.Tasks.Peek() {
						if !task.finished.Peek() {
							keep = append(keep, task)
						}
					}
					t.Tasks.Set(keep)
				}).Disabled(func() bool {
					for _, task := range t.Tasks.Get() {
						if task.finished.Get() {
							return false
						}
					}
					return true
				})
			})
		})
	})
}

var fileMenuIcons = func() map[*ui.SVG]ui.MenuIcon {
	icons := make(map[*ui.SVG]ui.MenuIcon)
	for _, svg := range []*ui.SVG{iconFolderOpenSVG, iconEditSVG, iconDownloadSVG, iconLinkSVG, iconCopySVG, iconDocumentSVG, iconLockSVG, iconBoxSVG, iconDeleteSVG} {
		if icon, err := mygo.NewMenuIconSVG(svg, true); err == nil {
			icons[svg] = icon
		}
	}
	return icons
}()

func (t *TerminalTab) fileMenu(a *App, f FileItem) func(*ui.Menu) {
	return func(m *ui.Menu) {
		styleMenu(m)
		m.ItemStyle(s.MinHeight(28), s.Padding(3, 9))
		m.SeparatorStyle(s.Margin(3, 7))
		selectFile := func(fn func()) func() {
			return func() { t.Selected.Set(f.Key()); fn() }
		}
		action := func(id string) func() {
			return selectFile(func() { t.fileAction(a, id) })
		}
		dialog := func(id string) func() {
			return selectFile(func() { t.openFileDialog(a, id) })
		}
		if f.IsDir {
			m.Item("进入").Icon(fileMenuIcons[iconFolderOpenSVG]).OnClick(selectFile(func() { t.Path.Set(f.Path); t.refreshFiles(a) }))
		} else {
			m.Item("编辑").Icon(fileMenuIcons[iconEditSVG]).OnClick(action("edit"))
		}
		m.Item("下载").Icon(fileMenuIcons[iconDownloadSVG]).OnClick(action("download"))
		m.Item("复制路径").Icon(fileMenuIcons[iconLinkSVG]).Content(func(ui.MenuItemContent) {
			// 菜单构建回调仅用于生成配置，行内容才与弹出层同时挂载和销毁。
			key := f.Key()
			t.fileHighlight.Set(key)
			ui.OnCleanup(func() {
				if t.fileHighlight.Peek() == key {
					t.fileHighlight.Set("")
				}
			})
			ui.Text("复制路径").Style(s.SingleLine(true))
		}).OnClick(selectFile(func() { ui.Current().WriteClipboard(f.Path) }))
		m.Separator()
		m.Item("重命名").Icon(fileMenuIcons[iconDocumentSVG]).OnClick(dialog("rename"))
		m.Item("创建副本").Icon(fileMenuIcons[iconCopySVG]).OnClick(action("copy"))
		m.Item("修改权限").Icon(fileMenuIcons[iconLockSVG]).OnClick(dialog("chmod"))
		label := "压缩与解压"
		if f.IsDir {
			label = "压缩"
		}
		m.Submenu(label, func(sub *ui.Menu) {
			sub.Item("压缩为 ZIP").OnClick(action("zip"))
			sub.Item("压缩为 tar.gz").OnClick(action("tar.gz"))
			if !f.IsDir {
				sub.Separator()
				sub.Item("解压").OnClick(action("extract"))
			}
		}).Icon(fileMenuIcons[iconBoxSVG])
		m.Separator()
		m.Item("删除").Icon(fileMenuIcons[iconDeleteSVG]).Danger().OnClick(dialog("delete"))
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
			confirmDialog(ui.NewSignal(true), "确认下载", summary+"\n文件保存到下载目录下的「年月日-时分秒」子目录；文件夹将按原目录结构下载。", "下载", func() {
				t.dialogOpen.Set("")
				t.startTask(a, "下载", func() []fileTaskItem {

					entries := make([]fileTaskItem, 0, len(paths))
					for _, path := range paths {
						entries = append(entries, fileTaskItem{path: path, run: func(dir string, progress terminal.TransferProgress) error {
							_, err := a.SSH.DownloadInBatch(sid, path, dir, progress)
							return err
						}})
					}
					return entries
				})
			})
			return
		}
		summary := confirmSummary("确定删除已选的", items)
		confirmDialog(ui.NewSignal(true), "确认删除", summary, "删除", func() {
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
	toolDialogShell(panel, title, func() {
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
						remoteFileIcon(f)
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
			btn = actionButton("确认删除", btnDanger, btnRegular, fn)
		}
		btn.Disabled(func() bool { return len(checked.Get()) == 0 || busy.Get() })
	})
	panel.Style(s.Width(660), s.Height(214+44*min(len(list), 9)), s.MaxHeight(s.Percent(86)))
}
