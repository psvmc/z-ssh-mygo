package appui

import (
	"fmt"
	"strconv"
	"strings"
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
	FileWidth                 *ui.Signal[float32]
	Tasks                     *ui.Signal[[]*fileTask]
	TaskOpen                  *ui.Signal[bool]
	listedDir                 string
	fileRequest               uint64
	screenEl                  *ui.Element
	inputEl                   *ui.Element
	currentCols               int
	currentRows               int
}

func newTerminalTab(id string, serverID int64, name, sessionID, home string, closeFn func()) *TerminalTab {
	return &TerminalTab{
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
		ShowFiles:    ui.NewSignal(true),
		Path:         ui.NewSignal(home),
		Files:        ui.NewSignalFunc([]FileItem{}, nil),
		Selected:     ui.NewSignal(""),
		Status:       ui.NewSignal("connected"),
		ToolOpen:     ui.NewSignal(false),
		toolScroll:   ui.NewScrollState(),
		toolKeyword:  ui.NewSignal(""),
		toolCategory: ui.NewSignal("全部"),
		ActiveTool:   ui.NewSignal(""),
		dialogOpen:   ui.NewSignal(""),
		FileFilter:   ui.NewSignal(""),
		fileMessage:  ui.NewSignal(""),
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
				return
			}
			if err != nil {
				t.fileMessage.Set("读取失败，请刷新重试")
				toastError(err)
				return
			}
			if resp.Path != "" {
				t.Path.Set(resp.Path)
			}
			if resp.Files == nil {
				resp.Files = []FileItem{}
			}
			t.listedDir = t.Path.Peek()
			t.Selected.Set("")
			t.Files.Set(resp.Files)
		})
	}()
}

func (t *TerminalTab) close(app *App) {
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
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Radius(10), s.Overflow(s.Clip),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}))).Children(func() {
		terminalToolbarView(a, t)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Stretch))).Children(func() {
			// 左侧终端主区域
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Gap(0))).Children(func() {
				terminalScreenView(a, t)
			})
			// 右侧文件面板（可开关）
			ui.Show(t.ShowFiles.Get, func() {
				ui.Box().Style(s.Of(s.Width(1), s.Height(s.Fill), s.Background(colBorder)))
				resizeHandle(t.FileWidth, 280, 800, -1, nil)
				filePanelView(a, t)
			})
		})
	})

	registerTerminalDialogs(a, t)
	t.taskDialog()
}

func terminalToolbarView(a *App, t *TerminalTab) {
	name := t.ServerName
	if name == "" {
		name = "SSH 终端"
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(52), s.Padding(0, 14), s.Gap(8), s.Align(s.Center), s.Background(colSurface), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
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
			termButton("重连", btnDefault, func() {
				a.reconnectTerminal(t)
			}).Disabled(func() bool { st := t.Status.Get(); return st == "connecting" || st == "reconnecting" })
			termButton("清屏", btnDefault, func() {
				t.clearScreen()
			})
		})
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Shrink(0))).Children(func() {
			termButton("常用工具", btnSuccess, func() { t.ToolOpen.Set(true) })
			termButton("常用指令", btnDefault, func() { a.openQuickCommandDialog(t) })
			termButton("服务统计", btnDefault, func() { a.openServiceStatsDialog(t) })
			ui.Show(func() bool { return t.AuthMethod.Get() == "password" }, func() {
				termButton("上传公钥", btnDefault, func() {
					sid := t.SessionID
					confirmDialog(ui.NewSignal(true), "上传公钥", "将本机公钥写入「"+t.ServerName+"」的 authorized_keys？", "上传", func() {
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
				label := "任务"
				if count > 0 {
					label += " " + strconv.Itoa(count)
				}
				termButton(label, btnDefault, func() { t.TaskOpen.Set(true) })
			})
			ui.Dynamic(func() {
				termButton(func() string {
					if t.ShowFiles.Get() {
						return "隐藏文件"
					}
					return "显示文件"
				}(), btnInfo, func() {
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

func filePanelView(a *App, t *TerminalTab) {
	ui.Column().Style(s.Of(s.Dynamic(func() s.Attr { return s.Width(t.FileWidth.Get()) }), s.MinWidth(280), s.Height(s.Fill), s.Gap(0),
		s.Background(colSurface))).OnFileDrop(func(paths []string) { t.uploadPaths(a, paths) }).Children(func() {
		filtered := ui.NewMemoFunc(t.filteredFiles, nil)
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
				icon("folder", 16, buttonColors[btnSuccess].text)
				ui.Text("远程文件").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText), s.NoWrap(true)))
				ui.Text(func() string { return strconv.Itoa(len(filtered.Get())) + " 项" }).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.SingleLine(true), s.MinWidth(0)))
				ui.Spacer()
				actionButton("上传", btnSuccess, btnToolbar, func() { t.openUploadDialog(a) })
				actionButton("+ 新建", btnDefault, btnToolbar, func() { t.openFileDialog(a, "create") })
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
				fileNavButton("back", "上级目录", func() {
					cur := strings.TrimRight(t.Path.Peek(), "/")
					if i := strings.LastIndex(cur, "/"); i > 0 {
						t.Path.Set(cur[:i])
					} else {
						t.Path.Set("/")
					}
					t.refreshFiles(a)
				})
				ui.TextInput(t.Path).Placeholder("输入路径，按 Enter 进入").OnSubmit(func() { t.refreshFiles(a) }).Style(s.Of(inputSt, s.Width(s.Auto), s.Grow(1), s.MinWidth(0), s.FontSize(13)))
				fileNavButton("refresh", "刷新", func() { t.refreshFiles(a) })
			})
			dlgSearchInput(t.FileFilter, "筛选文件名", 0).Style(s.Of(s.Width(s.Fill), s.Grow(0)))
		})
		ui.Show(func() bool { return len(filtered.Get()) > 0 }, func() {
			ui.ScrollView().Style(s.Of(s.Grow(1), s.MinHeight(0), s.Padding(4, 4))).Children(func() {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(1))).Children(func() {
					ui.For(filtered,
						func(f FileItem) string { return f.Key() }, func(f FileItem) {
							selected := func() bool { return t.Selected.Get() == f.Key() }
							ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(34), s.Padding(0, 10), s.Gap(8), s.Align(s.Center),
								s.Radius(6), s.Hover(s.Background(colSidebarHover)), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
									if selected() {
										return s.Background(colAccentSoft)
									}
									return s.Background(s.Transparent)
								}))).PopoverMenu(t.fileMenu(a, f)).OnPointer(func(e ui.PointerEvent) {
								if e.Kind != ui.PointerPress || e.Button != 0 {
									return
								}
								t.Selected.Set(f.Key())
								if e.Clicks == 2 {
									if f.IsDir {
										t.Path.Set(f.Path)
										t.refreshFiles(a)
									} else {
										t.fileAction(a, "edit")
									}
								}
							}).Children(func() {
								ic := "document"
								fg := colTextMuted
								if f.IsDir {
									ic, fg = "folder", colAccent
								} else if f.IsSymlink {
									ic, fg = "link", colInfoText
								}
								icon(ic, 15, fg)
								ui.Text(f.Name).Style(s.Of(s.FontSize(13), s.SingleLine(true), s.Grow(1),
									s.MinWidth(0), s.TextColor(colText))).Tooltip(f.Name)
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
		// 底部操作区
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Background(colSidebar),
			s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
				fileFooterBtn("进入", false, t.enterListedDir).Tooltip("在左侧终端进入当前目录")
				fileFooterBtn("批量删除", true, func() { t.openFileDialog(a, "batch-delete") })
				fileFooterBtn("批量下载", false, func() { t.dialogOpen.Set("file-batch-download") })
			})
			ui.Text("拖拽上传 · 双击打开 · 右键更多操作").
				Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.TextAlign(s.Center)))
		})
	})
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

func fileFooterBtn(label string, danger bool, onClick func()) ui.Element {
	kind := btnDefault
	if danger {
		kind = btnDanger
	}
	return actionButton(label, kind, btnToolbar, onClick).Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(0, 6)))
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

// filteredFiles 按文件名过滤当前目录列表（参考 SSHFilePanel 的 fileListFilter）。
func (t *TerminalTab) filteredFiles() []FileItem {
	files := t.Files.Get()
	q := strings.ToLower(strings.TrimSpace(t.FileFilter.Get()))
	if q == "" {
		return files
	}
	out := make([]FileItem, 0, len(files))
	for _, f := range files {
		if strings.Contains(strings.ToLower(f.Name), q) {
			out = append(out, f)
		}
	}
	return out
}

func termButton(label string, kind buttonKind, click func()) ui.Element {
	fg := buttonColors[kind].text
	key := strings.Fields(label)[0]
	glyph := map[string]string{"任务": "trend", "上传公钥": "upload", "常用工具": "grid", "常用指令": "operation", "服务统计": "data-analysis", "重连": "refresh", "清屏": "delete", "隐藏文件": "folder", "显示文件": "folder"}[key]
	return ui.Row().Label(label).Style(s.Of(buttonStyle(kind, btnToolbar), s.Padding(0, 7), s.Gap(5), s.Shrink(0))).OnClick(click).Children(func() {
		icon(glyph, 14, fg)
		ui.Text(label).Style(s.Of(s.FontSize(12), s.TextColor(fg), s.SingleLine(true)))
	})
}
