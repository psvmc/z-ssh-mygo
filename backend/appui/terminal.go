package appui

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

// FileItem 远程文件条目。
type FileItem struct {
	Name       string `json:"name"`
	Path       string `json:"path"`
	Resolve    string `json:"resolve_path"`
	IsDir      bool   `json:"is_dir"`
	IsSymlink  bool   `json:"is_symlink"`
	LinkTarget string `json:"link_target"`
	Size       int64  `json:"size"`
	ModTime    string `json:"mod_time"`
}

func (f FileItem) Key() string { return f.Path + "|" + f.Name }

// TerminalTab 一个 SSH 终端标签的完整状态。
type TerminalTab struct {
	countdown                 *ui.Signal[int]
	retryTimer                *time.Timer
	retryGeneration           int
	ID                        string
	ServerID                  int64
	AuthMethod                *ui.Signal[string]
	ServerName                string
	SessionID                 string
	HomePath                  string
	CloseFn                   func()
	Screen                    *termScreen
	Input                     *ui.Signal[string]
	RawMode                   *ui.Signal[bool]
	ShowFiles                 *ui.Signal[bool]
	Path                      *ui.Signal[string]
	Files                     *ui.Signal[[]FileItem]
	Selected                  *ui.Signal[string]
	fileHighlight             *ui.Signal[string]
	History                   []string
	HistoryIdx                int
	Status                    *ui.Signal[string]
	ToolOpen                  *ui.Signal[bool]
	toolScroll                *ui.ScrollState
	toolKeyword, toolCategory *ui.Signal[string]
	ActiveTool                *ui.Signal[string]
	dialogOpen                *ui.Signal[string]
	FileFilter                *ui.Signal[string]
	fileMessage               *ui.Signal[string]
	createKind                *ui.Signal[string]
	FileWidth                 *ui.Signal[float32]
	Tasks                     *ui.Signal[[]*fileTask]
	TaskOpen                  *ui.Signal[bool]
	dirEntering               *ui.Signal[bool]
	dirEnterSeq               uint64
	dirEnterAt                time.Time
	listedDir                 string
	fileRequest               uint64
	screenEl                  *ui.Element
	inputEl                   *ui.Element
	currentCols               int
	currentRows               int
}

func newTerminalTab(id string, serverID int64, name, sessionID, home string, closeFn func()) *TerminalTab {
	return &TerminalTab{countdown: ui.NewSignal(0),
		ID:         id,
		ServerID:   serverID,
		ServerName: name,
		AuthMethod: ui.NewSignal(""),
		SessionID:  sessionID,
		HomePath:   home,
		CloseFn:    closeFn,
		Screen:     newTermScreen(100, 30),
		Input:      ui.NewSignal(""),
		RawMode:    ui.NewSignal(true),
		FileWidth:  ui.NewSignal(float32(380)), Tasks: ui.NewSignalFunc([]*fileTask{}, nil), TaskOpen: ui.NewSignal(false),
		ShowFiles:     ui.NewSignal(true),
		Path:          ui.NewSignal(home),
		Files:         ui.NewSignalFunc([]FileItem{}, nil),
		Selected:      ui.NewSignal(""),
		fileHighlight: ui.NewSignal(""),
		Status:        ui.NewSignal("connected"),
		ToolOpen:      ui.NewSignal(false),
		toolScroll:    ui.NewScrollState(),
		toolKeyword:   ui.NewSignal(""),
		toolCategory:  ui.NewSignal("全部"),
		ActiveTool:    ui.NewSignal(""),
		dialogOpen:    ui.NewSignal(""),
		FileFilter:    ui.NewSignal(""),
		fileMessage:   ui.NewSignal(""),
		createKind:    ui.NewSignal("file"),
		dirEntering:   ui.NewSignal(false),
	}
}

func (t *TerminalTab) feed(data []byte) {
	t.Screen.Feed(data)
	if t.screenEl != nil {
		t.screenEl.Repaint()
	}
}

func (t *TerminalTab) send(text string) {
	if t.SessionID == "" {
		return
	}
	if err := t.rawSend(text); err != nil {
		toastError(err)
	}
}

func (t *TerminalTab) rawSend(text string) error {
	if t.SessionID == "" || doNativeInput == nil {
		return fmt.Errorf("会话未连接")
	}
	// 原生 UI 直接写入 SSH PTY，不经过 WebSocket
	return nativeInput(t.SessionID, text)
}

func (t *TerminalTab) runCommand(cmd string) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	t.History = append(t.History, cmd)
	t.HistoryIdx = len(t.History)
	t.send(cmd + "\r")
}

// dirEnterHold 进入目录动画的最短停留时间，避免加载过快时双击穿透到新列表。
const dirEnterHold = 300 * time.Millisecond

// enterDir 进入远程目录：显示切换动画并短暂屏蔽列表点击。
func (t *TerminalTab) enterDir(a *App, target string) {
	if t.SessionID == "" {
		return
	}
	t.dirEnterSeq++
	t.dirEnterAt = time.Now()
	t.dirEntering.Set(true)
	t.Path.Set(target)
	t.refreshFiles(a)
}

// finishDirEnter 目录加载完成后，等待动画最短时长结束再关闭遮罩。
func (t *TerminalTab) finishDirEnter(a *App) {
	if !t.dirEntering.Peek() {
		return
	}
	seq := t.dirEnterSeq
	remain := dirEnterHold - time.Since(t.dirEnterAt)
	if remain <= 0 {
		t.dirEntering.Set(false)
		return
	}
	time.AfterFunc(remain, func() {
		a.schedule(func() {
			if seq == t.dirEnterSeq && t.dirEntering.Peek() {
				t.dirEntering.Set(false)
			}
		})
	})
}

func (t *TerminalTab) refreshFiles(app *App) {
	sid, path := t.SessionID, t.Path.Peek()
	t.fileRequest++
	generation := t.fileRequest
	if sid == "" {
		return
	}
	t.fileMessage.Set("正在读取目录…")
	go func() {
		var resp struct {
			Success  bool       `json:"success"`
			Path     string     `json:"path"`
			HomePath string     `json:"home_path"`
			Files    []FileItem `json:"files"`
			Error    string     `json:"error"`
		}
		err := app.Client.Get(withQuery("/api/ssh/files", map[string]string{
			"session_id": sid, "path": path,
		}), &resp)
		app.schedule(func() {
			if generation != t.fileRequest || t.SessionID != sid {
				return
			}
			t.fileMessage.Set("")
			if t.Path.Peek() != path {
				t.finishDirEnter(app)
				return
			}
			if err != nil {
				t.fileMessage.Set("读取失败，请刷新重试")
				toastError(err)
				t.finishDirEnter(app)
				return
			}
			if resp.Path != "" {
				t.Path.Set(resp.Path)
			}
			if resp.Files == nil {
				resp.Files = []FileItem{}
			}
			// 进入新目录时清空文件名筛选（参考 useRemoteFiles：remotePath 变化时重置 fileListFilter）。
			newListed := t.Path.Peek()
			if t.listedDir != "" && t.listedDir != newListed {
				t.FileFilter.Set("")
			}
			t.listedDir = newListed
			t.Selected.Set("")
			t.fileHighlight.Set("")
			t.Files.Set(resp.Files)
			t.finishDirEnter(app)
		})
	}()
}

func (t *TerminalTab) close(app *App) {
	t.cancelRetry()
	t.dirEnterSeq++
	t.dirEntering.Set(false)
	if t.CloseFn != nil {
		t.CloseFn()
		t.CloseFn = nil
	}
	t.SessionID = ""
	t.listedDir = ""
	t.fileRequest++
}

// terminalView 复刻参考 SSHTerminal：TerminalToolbar + 终端/文件面板左右分栏。
func (a *App) terminalView(t *TerminalTab) {
	connecting := func() bool {
		status := t.Status.Get()
		return status == "connecting" || status == "reconnecting"
	}
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(10), s.Overflow(s.Clip),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}))).Children(func() {
		// 保留终端布局和 PTY 尺寸计算，只暂停当前会话工作区的输入。
		ui.Column().Style(fullSize).Disabled(connecting).Children(func() {
			terminalToolbarView(a, t)
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch))).Children(func() {
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(0))).Children(func() {
					terminalScreenView(a, t)
				})
				ui.Show(t.ShowFiles.Get, func() {
					ui.Box().Style(s.Of(s.Width(1), s.Height(s.Fill), s.Background(colBorder)))
					resizeHandle(t.FileWidth, 280, 800, -1, nil)
					filePanelView(a, t)
				})
			})
		})
		ui.Show(connecting, func() { connectionOverlay(t) })
	})

	registerTerminalDialogs(a, t)
	t.taskDialog()
}

func connectionOverlay(t *TerminalTab) {
	ui.Column().Label("连接遮罩").Style(s.Position(s.Absolute), s.Top(0), s.Bottom(0), s.Left(0), s.Right(0),
		s.Align(s.Center), s.Justify(s.Center), s.Background(colSurface.Alpha(.62))).Children(func() {
		ui.Row().Style(s.Width(312), s.MaxWidth(s.Percent(90)), s.Padding(18, 20), s.Gap(14), s.Align(s.Center),
			s.Radius(12), s.Background(colElevated), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 5, Blur: 20, Color: colShadow})).Children(func() {
			ui.Box().Style(s.Width(40), s.Height(40), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center),
				s.Radius(12), s.Background(colAccentSoft)).Children(func() {
				ui.Spinner().Style(s.Width(22), s.Height(22), s.TextColor(drawerGreen))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(func() string {
					if t.Status.Get() == "reconnecting" {
						return "正在重新连接服务器…"
					}
					return "正在连接服务器…"
				}).Style(titleSt, s.FontSize(15))
				name := t.ServerName
				if name == "" {
					name = "SSH 终端"
				}
				ui.Text(name).Style(subtleSt, s.Width(s.Fill), s.SingleLine(true)).Tooltip(name)
			})
		})
	})
}

func terminalToolbarView(a *App, t *TerminalTab) {
	name := t.ServerName
	if name == "" {
		name = "SSH 终端"
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(48), s.Padding(0, 14), s.Gap(8), s.Align(s.Center), s.Background(colSurface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Grow(1), s.Basis(0), s.MinWidth(0))).Children(func() {
			icon("monitor", 17, colTextMuted)
			ui.Text(name).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.MinWidth(0), s.SingleLine(true))).Tooltip(name)
			ui.Dynamic(func() {
				status := t.Status.Get()
				fg, bg := colDangerText, colDangerSoft
				switch status {
				case "connected":
					fg, bg = buttonColors[btnSuccess].text, colAccentSoft
				case "connecting", "reconnecting":
					fg, bg = buttonColors[btnWarning].text, colWarningSoft
				}
				ui.Row().Style(s.Of(s.Height(22), s.Padding(0, 8), s.Gap(5), s.Background(bg), s.Radius(11), s.Align(s.Center), s.Shrink(0))).Children(func() {
					ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(3), s.Background(statusColor(status))))
					ui.Text(statusLabel(status)).Style(s.Of(s.FontSize(12), s.TextColor(fg), s.NoWrap(true)))
				})
			})
			ui.Dynamic(func() {
				if n := t.countdown.Get(); n > 0 {
					ui.Textf("%d 秒后重连", n).Style(subtleSt)
					listButton("取消", btnDefault, t.cancelRetry)
				}
			})

			termButton("重连", iconRefreshSVG, btnDefault, func() {
				a.reconnectTerminal(t)
			}).Disabled(func() bool { st := t.Status.Get(); return st == "connecting" || st == "reconnecting" })
			termButton("清屏", iconEraserSVG, btnDefault, func() {
				t.clearScreen()
			})
		})
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Shrink(0))).Children(func() {
			termButton("常用工具", termToolbox, btnSuccess, func() { t.ToolOpen.Set(true) })
			termButton("常用指令", termCommand, btnViolet, func() { a.openQuickCommandDialog(t) })
			termButton("服务统计", termChart, btnCyan, func() { a.openServiceStatsDialog(t) })
			ui.Show(func() bool { return t.AuthMethod.Get() == "password" }, func() {
				termButton("上传公钥", termKey, btnWarning, func() {
					sid := t.SessionID
					confirmDialogWithGlyph(termKey, btnWarning, ui.NewSignal(true), "上传公钥", "将本机公钥写入「"+t.ServerName+"」的 authorized_keys？\n\n若本机没有密钥，将在 ~/.ssh 下生成 Ed25519 密钥对。新私钥不设口令，仅保存在本机。", "上传", func() {
						go func() {
							var resp struct{ Message string }
							if err := a.Client.Post(withQuery("/api/ssh/install-pubkey", map[string]string{"session_id": sid}), nil, &resp); err != nil {
								a.postError(err)
								return
							}
							a.schedule(func() { toast(resp.Message) })
						}()
					})
				}).Disabled(func() bool { return t.Status.Get() != "connected" })
			})
			ui.Dynamic(func() {
				count := 0
				for _, task := range t.Tasks.Get() {
					if !task.finished.Get() {
						count++
					}
				}
				termAction("任务", termTasks, btnRose, count, func() { t.TaskOpen.Set(true) })
			})
			ui.Dynamic(func() {
				label, glyph := "显示文件", termShowFiles
				if t.ShowFiles.Get() {
					label, glyph = "隐藏文件", termHideFiles
				}
				termButton(label, glyph, btnInfo, func() {
					v := !t.ShowFiles.Peek()
					t.ShowFiles.Set(v)
					if v {
						t.refreshFiles(a)
					}
				})
			})
		})
	})
}

func statusColor(status string) style.Color {
	switch status {
	case "connected":
		return colStatusOK
	case "connecting", "reconnecting":
		return colStatusWarn
	default:
		return colStatusErr
	}
}

func statusLabel(status string) string {
	switch status {
	case "connected":
		return "已连接"
	case "connecting":
		return "连接中…"
	case "reconnecting":
		return "重连中…"
	case "error":
		return "连接失败"
	default:
		return "未连接"
	}
}

func (t *TerminalTab) clearScreen() {
	t.Screen.mu.Lock()
	t.Screen.wrapPending = false
	t.Screen.anchor, t.Screen.extent = 0, 0
	t.Screen.lines = make([][]termCell, t.Screen.rows)
	for i := range t.Screen.lines {
		t.Screen.lines[i] = t.Screen.blankLine()
	}
	t.Screen.curLine, t.Screen.curCol, t.Screen.scroll = 0, 0, 0
	t.Screen.mu.Unlock()
	if t.screenEl != nil {
		t.screenEl.Repaint()
	}
}

// terminalScreenView 复刻参考 TerminalScreen：GPU 绘制屏幕 + 输入行（IME、历史、控制键）。
func terminalScreenView(a *App, t *TerminalTab) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(0), s.Padding(terminalInset), s.Background(colTermScreenBG))).Children(func() {
		// 终端绘制和鼠标选区共用 terminalInset。
		var screenEl ui.Element
		t.screenEl = &screenEl
		ui.Box().Ref(&screenEl).
			Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Overflow(s.Clip), s.Radius(4),
				s.Background(colTermScreenBG),
				s.Padding(8, 8), s.Cursor(s.CursorText))).
			Focusable().OnPointer(func(e ui.PointerEvent) {
			if e.Button == 1 && e.Kind == ui.PointerPress {
				if text := t.Screen.takeSelection(); text != "" {
					ui.Current().WriteClipboard(text)
				} else {
					t.send(ui.Current().Clipboard().Text())
				}
				if t.inputEl != nil {
					t.inputEl.Focus()
				}
			} else if e.Button == 0 {
				t.Screen.selectAt(e, screenEl.LayoutBounds())
			}
			screenEl.Repaint()
		}).OnScroll(func(e ui.ScrollEvent) bool {
			if e.DY == 0 {
				return false
			}
			step := max(1, int(e.DY/18))
			if e.DY < 0 {
				step = min(-1, int(e.DY/18))
			}
			t.Screen.scrollBy(-step)
			screenEl.Repaint()
			return true
		}).OnClick(func() {
			if t.inputEl != nil {
				t.inputEl.Focus()
			}
		}).Draw(func(p *ui.Painter, r ui.Rect) {
			r.X += terminalInset
			r.Y += terminalInset
			r.W -= 2 * terminalInset
			r.H -= 2 * terminalInset
			if r.W < terminalCellWidth || r.H < cellHForFont() {
				return
			}
			cols := max(1, int(r.W/terminalCellWidth))
			rows := max(1, int(r.H/cellHForFont()))
			if cols != t.currentCols || rows != t.currentRows {
				t.currentCols, t.currentRows = cols, rows
				t.Screen.resize(cols, rows)
				if t.SessionID != "" && doResizeNative != nil {
					go resizeNative(t.SessionID, rows, cols)
				}
			}
			t.Screen.paint(p, r, p.Theme().Dark, t.inputEl != nil && t.inputEl.Focused())
		})

		// 输入行：支持中文 IME、历史、控制键
		input := ui.TextInput(t.Input).Placeholder("终端输入 · Ctrl+C 中断，↑↓ 历史")
		input.Style(s.Of(s.Position(s.Absolute), s.Left(8), s.Bottom(8), s.Width(2), s.Height(18), s.Padding(0), s.Opacity(0)))
		var inputEl ui.Element
		t.inputEl = &inputEl
		input.Ref(&inputEl)
		inputEl.OnFocus(func(bool) { screenEl.Repaint() })
		ui.Watch(func() bool {
			return a.ActiveTab.Get() == t.ID && t.Status.Get() == "connected" && t.dialogOpen.Get() == "" && !t.ToolOpen.Get()
		}, func(visible, _ bool) {
			if visible {
				a.schedule(func() {
					if a.ActiveTab.Peek() == t.ID && t.dialogOpen.Peek() == "" && !t.ToolOpen.Peek() && t.inputEl == &inputEl {
						inputEl.Focus()
					}
				})
			}
		})
		input.OnSubmit(func() {
			if t.RawMode.Peek() {
				t.send("\r")
				return
			}
			line := t.Input.Peek()
			t.Input.Set("")
			t.runCommand(line)
		})
		input.OnTextKey(func(k ui.TextKey) bool {
			if t.RawMode.Peek() {
				if k.Mods&ui.Ctrl != 0 && k.Key == ui.KeyC {
					if text := t.Screen.takeSelection(); text != "" {
						ui.Current().WriteClipboard(text)
						screenEl.Repaint()
						return true
					}
				}
				if k.Mods&ui.Ctrl != 0 && k.Key == ui.KeyV {
					cb := ui.Current().Clipboard()
					if paths, err := cb.Data(transfer.FileList).Files(); err == nil && len(paths) > 0 && t.ShowFiles.Peek() {
						confirmDialog(ui.NewSignal(true), "上传文件", fmt.Sprintf("将 %d 个文件上传到 %s？", len(paths), t.listedDir), "上传", func() { t.uploadPaths(a, paths) })
					} else {
						t.send(cb.Text())
					}
					return true
				}
				if seq := keyToANSI(k); seq != "" {
					t.send(seq)
					return true
				}
				return false
			}
			switch {
			case k.Key == ui.KeyUp && k.Mods == 0:
				if len(t.History) > 0 {
					if t.HistoryIdx > 0 {
						t.HistoryIdx--
					}
					t.Input.Set(t.History[t.HistoryIdx])
				}
				return true
			case k.Key == ui.KeyDown && k.Mods == 0:
				if len(t.History) > 0 {
					if t.HistoryIdx < len(t.History) {
						t.HistoryIdx++
					}
					if t.HistoryIdx == len(t.History) {
						t.Input.Set("")
					} else {
						t.Input.Set(t.History[t.HistoryIdx])
					}
				}
				return true
			case k.Key == ui.KeyTab && k.Mods == 0:
				t.send("\t")
				return true
			case k.Mods&ui.Ctrl != 0 && k.Key == ui.KeyC:
				t.Input.Set("")
				t.send("\x03")
				return true
			case k.Mods&ui.Ctrl != 0 && k.Key == ui.KeyD:
				t.send("\x04")
				return true
			case k.Mods&ui.Ctrl != 0 && k.Key == ui.KeyL:
				t.send("clear\r")
				return true
			case k.Key == ui.KeyEscape && k.Mods == 0:
				t.send("\x1b")
				return true
			}
			return false
		})
		ui.Watch(t.Input.Get, func(text, prev string) {
			if !t.RawMode.Peek() {
				return
			}
			if len(text) > len(prev) && strings.HasPrefix(text, prev) {
				t.send(text[len(prev):])
			}
			if text != "" {
				t.Input.Set("")
			}
		})
	})
}

func keyToANSI(k ui.TextKey) string {
	switch k.Key {
	case ui.KeyEnter:
		return "\r"
	case ui.KeyBackspace:
		return "\x7f"
	case ui.KeyTab:
		return "\t"
	case ui.KeyEscape:
		return "\x1b"
	case ui.KeyUp:
		return "\x1b[A"
	case ui.KeyDown:
		return "\x1b[B"
	case ui.KeyRight:
		return "\x1b[C"
	case ui.KeyLeft:
		return "\x1b[D"
	case ui.KeyHome:
		return "\x1b[H"
	case ui.KeyEnd:
		return "\x1b[F"
	case ui.KeyDelete:
		return "\x1b[3~"
	case ui.KeyPageUp:
		return "\x1b[5~"
	case ui.KeyPageDown:
		return "\x1b[6~"
	}
	if k.Mods&ui.Ctrl != 0 && k.Key >= ui.KeyA && k.Key <= ui.KeyZ {
		return string(rune('a'+int(k.Key-ui.KeyA)) - 'a' + 1)
	}
	return ""
}

func fileNavButton(glyph, label string, click func()) {
	ui.Box().Label(label).Tooltip(label).Style(s.Of(buttonStyle(btnDefault, btnRegular), s.Width(32), s.Padding(0), s.Shrink(0))).OnClick(click).Children(func() { icon(glyph, 15, colTextMuted) })
}

var fileHelpIcon = parseIcon(`<circle cx="12" cy="12" r="9.5"/><path d="M9 9a3 3 0 1 1 4.5 2.6Q12 12.4 12 14"/><circle cx="12" cy="17" r=".55" fill="currentColor"/>`)

func filePanelView(a *App, t *TerminalTab) {
	dragging := ui.NewSignal(false)
	ui.Column().Style(s.Of(s.Dynamic(func() s.Attr { return s.Width(t.FileWidth.Get()) }), s.MinWidth(280), s.Height(s.Fill), s.Gap(0),
		s.Background(colSurface))).OnFileDragOver(dragging.Set).OnFileDrop(func(paths []string) { t.uploadPaths(a, paths) }).Children(func() {
		filtered := ui.NewMemoFunc(t.filteredFiles, nil)
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
				icon("folder", 16, buttonColors[btnSuccess].text)
				ui.Text("远程文件").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.NoWrap(true)))
				ui.Box().Label("文件操作提示").Tooltip("拖拽上传 · 双击打开 · 右键更多操作").
					Style(s.Of(s.Width(18), s.Height(22), s.Shrink(0), s.Radius(5), s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(colAccentSoft)))).Children(func() { drawerGlyph(fileHelpIcon, 15, colTextMuted) })
				ui.Text(func() string { return strconv.Itoa(len(filtered.Get())) + " 项" }).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.SingleLine(true), s.MinWidth(0)))
				ui.Spacer()
				actionButton("上传", btnSuccess, btnToolbar, func() { t.openUploadDialog(a) })
				actionMenu("新建", btnToolbar, func(m *ui.Menu) {
					m.Item("新建文件夹").OnClick(func() { t.openFileDialog(a, "create-dir") })
					m.Item("新建文件").OnClick(func() { t.openFileDialog(a, "create-file") })
					m.Item("软连接").OnClick(func() { t.openFileDialog(a, "symlink") })
				})
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
				ui.TextInput(t.Path).Placeholder("输入路径，按 Enter 进入").OnSubmit(func() {
					target := strings.TrimSpace(t.Path.Peek())
					if target == "" {
						return
					}
					if normRemoteDir(target) != normRemoteDir(t.listedDir) {
						t.enterDir(a, target)
					} else {
						t.refreshFiles(a)
					}
				}).Style(s.Of(inputSt, s.Width(s.Auto), s.Grow(1), s.MinWidth(0), s.FontSize(13)))
				fileNavButton("refresh", "刷新", func() { t.refreshFiles(a) })
			})
			dlgSearchInput(t.FileFilter, "筛选文件名", 0).Style(s.Of(s.Width(s.Fill), s.Grow(0)))
		})
		// 顶部「上一级」：已连接时始终显示；位于根目录时禁用点击。
		ui.Show(func() bool {
			p := strings.TrimSpace(t.Path.Get())
			return t.Status.Get() == "connected" && p != ""
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 4, 0, 4), s.Shrink(0))).Children(func() {
				// 与文件/目录条目一致，双击才进入上一级；根目录时禁用。
				ui.Row().Tooltip(func() string {
					if t.Path.Get() == "/" {
						return "已在根目录"
					}
					return "双击返回上一级目录"
				}).Disabled(func() bool { return t.Path.Get() == "/" }).Style(s.Of(
					s.Width(s.Fill), s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Radius(6),
					s.Dynamic(func() s.Attr {
						if t.Path.Get() == "/" {
							return s.Of(s.Background(s.Transparent), s.Cursor(s.CursorDefault))
						}
						return s.Of(s.Hover(s.Background(colSidebarHover)), s.Cursor(s.CursorPointer))
					}))).OnPointer(func(e ui.PointerEvent) {
					if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
						t.goParentDir(a)
					}
				}).Children(func() {
					icon("back", 15, colTextMuted)
					ui.Text("上一级").Style(s.Of(s.FontSize(13), s.Grow(1), s.MinWidth(0), s.TextColor(colText)))
				})
			})
		})
		ui.Box().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Disabled(func() bool { return t.dirEntering.Get() }).Children(func() {
			ui.Show(func() bool { return len(filtered.Get()) > 0 }, func() {
				ui.ScrollView().Style(s.Of(s.Grow(1), s.MinHeight(0), s.Padding(4, 4))).Children(func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(1))).Children(func() {
						ui.For(filtered,
							func(f FileItem) string { return f.Key() }, func(f FileItem) {
								selected := func() bool { return t.fileHighlight.Get() == f.Key() }
								ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center),
									s.Radius(6), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
										if selected() {
											return s.Background(colAccentSoft)
										}
										return s.Of(s.Background(s.Transparent), s.Hover(s.Background(colSidebarHover)))
									}))).PopoverMenu(t.fileMenu(a, f)).OnPointer(func(e ui.PointerEvent) {
									if e.Kind != ui.PointerPress || e.Button != 0 {
										return
									}
									t.Selected.Set(f.Key())
									t.fileHighlight.Set(f.Key())
									if e.Clicks == 2 {
										if f.IsDir {
											t.enterDir(a, f.Path)
										} else {
											t.fileAction(a, "edit")
										}
									}
								}).Children(func() {
									ui.Box().Style(s.Of(s.Position(s.Absolute), s.Left(0), s.Top(8), s.Bottom(8), s.Width(3), s.Radius(2), s.Background(colAccent))).Hidden(func() bool { return !selected() })
									remoteFileIcon(f)
									ui.Text(f.Name).Style(s.Of(s.FontSize(13), s.SingleLine(true), s.Grow(1),
										s.MinWidth(0), s.Dynamic(func() s.Attr {
											if selected() {
												return s.Of(s.TextColor(colAccentHover), s.FontWeight(s.Semibold))
											}
											return s.TextColor(colText)
										}))).Tooltip(f.Name)
									if !f.IsDir {
										ui.Text(formatSize(f.Size)).Style(s.Of(s.FontSize(12), s.Shrink(0), s.TextColor(colTextMuted)))
									}
								})
							})
					})
				})
			}, func() {
				ui.Column().Style(s.Of(s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8), s.Padding(24, 16))).Children(func() {
					ui.Dynamic(func() {
						switch {
						case t.Status.Get() != "connected":
							icon("connection", 28, colTextMuted)
							ui.Text("连接后显示远程文件").Style(subtleSt)
						case t.fileMessage.Get() != "":
							icon("folder", 26, colTextMuted)
							ui.Text(t.fileMessage.Get()).Style(subtleSt)
						case len(t.Files.Get()) > 0:
							icon("search", 26, colTextMuted)
							ui.Text("没有匹配的文件").Style(subtleSt)
							listButton("清除筛选", btnInfo, func() { t.FileFilter.Set("") })
						default:
							icon("folder-open", 30, colTextMuted)
							ui.Text("当前目录为空").Style(subtleSt)
						}
					})
				})
			})
			ui.Show(t.dirEntering.Get, func() { dirEnterOverlay() })
		})
		// 底部操作区
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Background(colSidebar),
			s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				fileFooterBtn("终端进入", termCommand, btnSuccess, t.enterListedDir).Tooltip("在左侧终端进入当前目录")
				fileFooterBtn("批量删除", iconDeleteSVG, btnDanger, func() { t.openFileDialog(a, "batch-delete") })
				fileFooterBtn("批量下载", iconDownloadSVG, btnDefault, func() { t.dialogOpen.Set("file-batch-download") })
			})
		})
		ui.Show(dragging.Get, func() {
			ui.Dynamic(func() {
				// 目录成功载入后才会更新 listedDir 和文件列表。
				t.Files.Get()
				t.Status.Get()
				fileDropOverlay(t.uploadDirectory())
			})
		})
	})
}

// dirEnterOverlay 进入目录时的居中过渡动画，仅覆盖文件列表区域并拦截点击。
func dirEnterOverlay() {
	ui.Column().Label("正在进入目录遮罩").Style(s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0),
		s.Background(colSurface.Alpha(.86)), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorProgress),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond}, Opacity: true}),
		s.Enter(s.Opacity(0)))).OnClick(func() {}).Children(func() {
		ui.Column().Style(s.Of(s.Gap(10), s.Align(s.Center), s.Justify(s.Center),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond}, Pose: true}),
			s.Enter(s.Translate(0, 8)))).Children(func() {
			ui.Box().Style(s.Of(s.Width(42), s.Height(42), s.Radius(21), s.Background(colAccentSoft), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				ui.Spinner().Style(s.Of(s.Width(22), s.Height(22), s.TextColor(drawerGreen)))
			})
			ui.Text("正在进入目录…").Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
		})
	})
}

// goParentDir 返回远程文件面板的上一级目录（根目录时保持 "/"）。
func (t *TerminalTab) goParentDir(a *App) {
	cur := strings.TrimRight(t.Path.Peek(), "/")
	if i := strings.LastIndex(cur, "/"); i > 0 {
		t.enterDir(a, cur[:i])
	} else {
		t.enterDir(a, "/")
	}
}

func (t *TerminalTab) enterListedDir() {
	if t.SessionID == "" || t.Status.Peek() != "connected" {
		toast("请先连接服务器")
		return
	}
	if t.Screen.normal != nil {
		toast("请先返回终端命令行")
		return
	}
	dir := t.listedDir
	if dir == "" || dir != t.Path.Peek() {
		toast("请先刷新目录")
		return
	}
	// PTY 会把换行、Tab 等控制字符当作按键，即使路径已加引号。
	if !strings.HasPrefix(dir, "/") || strings.IndexFunc(dir, unicode.IsControl) >= 0 {
		toast("无法在终端中进入该路径")
		return
	}
	t.runCommand("cd " + shellQuotePath(dir))
	if t.inputEl != nil {
		t.inputEl.Focus()
	}
}

func fileFooterBtn(label string, glyph *ui.SVG, kind buttonKind, onClick func()) ui.Element {
	return ui.ButtonBase().Label(label).OnClick(onClick).
		Style(buttonStyle(kind, btnToolbar), s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, 3), s.Gap(4)).
		Children(func() {
			drawerGlyph(glyph, 14, buttonColors[kind].text)
			ui.Text(label).Style(s.FontSize(12), s.TextColor(buttonColors[kind].text), s.SingleLine(true))
		})
}

func formatSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return strconv.FormatInt(n, 10)
	}
}

func (t *TerminalTab) selectedFile() (FileItem, bool) {
	key := t.Selected.Peek()
	for _, f := range t.Files.Peek() {
		if f.Key() == key {
			return f, true
		}
	}
	return FileItem{}, false
}

// fileAction 执行无需额外参数的文件操作。
func (t *TerminalTab) fileAction(app *App, action string) {
	f, ok := t.selectedFile()
	if !ok {
		toast("请先选择文件")
		return
	}
	var method, path string
	q := map[string]string{"session_id": t.SessionID}
	switch action {
	case "download":
		q["path"] = f.Path
		q["open_folder"] = "1"
		method, path = "GET", withQuery("/api/ssh/download", q)
	case "tar.gz", "zip":
		q["path"] = f.Path
		q["format"] = action
		method, path = "POST", withQuery("/api/ssh/compress", q)
	case "extract":
		q["path"] = f.Path
		method, path = "POST", withQuery("/api/ssh/extract", q)
	case "copy":
		q["path"] = f.Path
		method, path = "POST", withQuery("/api/ssh/copy", q)
	case "edit":
		q["path"] = f.Path
		method, path = "POST", withQuery("/api/ssh/edit", q)
	default:
		return
	}
	go func() {
		var resp map[string]any
		err := app.Client.Call(method, path, nil, &resp)
		if err != nil {
			app.postError(err)
			return
		}
		app.schedule(func() {
			if msg := MapString(resp, "message"); msg != "" {
				toast(msg)
			}
			t.refreshFiles(app)
		})
	}()
}

func nativeInput(sessionID, chunk string) error {
	return doNativeInput(sessionID, chunk)
}

func resizeNative(sessionID string, rows, cols int) error {
	return doResizeNative(sessionID, rows, cols)
}

var (
	doNativeInput  func(sessionID, chunk string) error
	doResizeNative func(sessionID string, rows, cols int) error
)

// BindTerminalIO 绑定原生终端输入/尺寸回调（由 main 注入）。
func BindTerminalIO(input func(string, string) error, resize func(string, int, int) error) {
	doNativeInput, doResizeNative = input, resize
}

// filteredFiles 按文件名过滤当前目录列表，并按参考项目 sortedFiles 规则排序：
// 文件夹在前、文件在后，同类按名称本地化升序（参考 useRemoteFiles.js）。
func (t *TerminalTab) filteredFiles() []FileItem {
	files := t.Files.Get()
	q := strings.ToLower(strings.TrimSpace(t.FileFilter.Get()))
	if q == "" {
		return sortFileItems(files, false)
	}
	out := make([]FileItem, 0, len(files))
	for _, f := range files {
		if strings.Contains(strings.ToLower(f.Name), q) {
			out = append(out, f)
		}
	}
	return sortFileItems(out, false)
}

var (
	termToolbox   = parseIcon(`<rect x="2" y="7" width="20" height="14" rx="2.5"/><path d="M8 7V5a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2M2 13h20M7 11.5v3M17 11.5v3"/>`)
	termCommand   = parseIcon(`<rect x="2" y="3.5" width="20" height="17" rx="3"/><path d="m6.5 8 4 4-4 4M13 16h4.5"/>`)
	termChart     = parseIcon(`<path d="M3 3v16a2 2 0 0 0 2 2h16M8 16v-5m5 5V4m5 12V8" stroke-width="2.2"/>`)
	termKey       = parseIcon(`<path d="M14 13.5a5.8 5.8 0 1 0-3.5-3.5L2.5 18v3.5H7V19h3v-3z"/><circle cx="16.5" cy="7.5" r="1.1"/>`)
	termTasks     = parseIcon(`<rect x="8" y="2" width="8" height="4" rx="1.5"/><path d="M8 4H6a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V6a2 2 0 0 0-2-2h-2M8 13l3 3 5-6"/>`)
	termHideFiles = parseIcon(`<rect x="2" y="3.5" width="20" height="17" rx="2.5"/><path d="M15.5 4v16M7 9l3 3-3 3"/>`)
	termShowFiles = parseIcon(`<rect x="2" y="3.5" width="20" height="17" rx="2.5"/><path d="M15.5 4v16M10 9l-3 3 3 3"/>`)
)

func termButton(label string, glyph *ui.SVG, kind buttonKind, click func()) ui.Element {
	return termAction(label, glyph, kind, 0, click)
}

func termAction(label string, glyph *ui.SVG, kind buttonKind, count int, click func()) ui.Element {
	fg := buttonColors[kind].text
	base := buttonStyle(kind, btnToolbar)
	if kind == btnDefault {
		base = s.Of(base, s.BorderColor(s.Transparent), s.Background(s.Transparent), s.Hover(s.Background(colMuted)))
	}
	return ui.ButtonBase().Label(label).Style(base, s.Padding(0, 6), s.Gap(5), s.Shrink(0)).OnClick(click).Children(func() {
		drawerGlyph(glyph, 16, fg)
		ui.Text(label).Style(s.FontSize(12), s.TextColor(fg), s.SingleLine(true))
		if count > 0 {
			ui.Box().Style(s.Height(16), s.MinWidth(16), s.Padding(0, 4), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Background(buttonColors[kind].fill)).Children(func() {
				ui.Text(strconv.Itoa(count)).Style(s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(fg))
			})
		}
	})
}
