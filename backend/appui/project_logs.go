package appui

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

type projectLogSource struct {
	browse  func(string) (string, []FileItem, error)
	analyze func(string, int) (terminal.LogAnalysisResult, error)
}

func logAnalysisDialog(app *App, t *TerminalTab, panel ui.Element) {
	sid := t.SessionID
	source := projectLogSource{
		browse: func(dir string) (string, []FileItem, error) {
			var res struct {
				Path  string
				Files []FileItem
			}
			err := app.Client.Get(withQuery("/api/ssh/files", map[string]string{"session_id": sid, "path": dir}), &res)
			return res.Path, res.Files, err
		},
		analyze: func(file string, n int) (terminal.LogAnalysisResult, error) {
			var res struct{ Data terminal.LogAnalysisResult }
			err := app.Client.Post("/api/ssh/log/analyze", map[string]any{"session_id": sid, "path": file, "lines": n}, &res)
			return res.Data, err
		},
	}
	dir := t.listedDir
	if dir == "" {
		dir = t.Path.Peek()
	}
	if dir == "" {
		dir = "/"
	}
	selected := ""
	if f, ok := t.selectedFile(); ok && !f.IsDir {
		selected = f.Path
	}
	projectLogView(app, panel, t.ServerName, dir, selected, source)
}

func logLineLimit(raw string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n < 1 || n > 20000 {
		return 0, fmt.Errorf("请输入 1 至 20000 之间的整数")
	}
	return n, nil
}

// logIconTile 图标底座：圆角柔和底色上放线性图标。
func logIconTile(glyph string, size, iconSize float32, fg, bg s.Color) ui.Element {
	return ui.Box().Style(s.Of(s.Width(size), s.Height(size), s.Radius(size/4), s.Shrink(0),
		s.Align(s.Center), s.Justify(s.Center), s.Background(bg))).Children(func() {
		icon(glyph, iconSize, fg)
	})
}

// logSearchBox 带前置图标与清除按钮的搜索框。
func logSearchBox(value *ui.Signal[string], placeholder string) ui.Element {
	return ui.Row().Style(s.Of(s.Grow(1), s.MinWidth(120), s.Height(32), s.Radius(8), s.Background(colSurface),
		s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(0, 8), s.Gap(6), s.Align(s.Center))).Children(func() {
		icon("search", 14, colTextMuted)
		ui.TextInput(value).Placeholder(placeholder).
			Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(28), s.Padding(0), s.BorderWidth(0), s.FontSize(12),
				s.Background(s.Transparent), s.TextColor(colText)))
		ui.Show(func() bool { return value.Get() != "" }, func() {
			ui.Box().Label("清除搜索").Style(s.Of(s.Width(18), s.Height(18), s.Radius(999), s.Align(s.Center),
				s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Background(colMuted))).Tooltip("清除搜索").
				OnClick(func() { value.Set("") }).Children(func() { icon("close", 10, colTextMuted) })
		})
	})
}

// logPathField 路径输入框（等宽字体 + 前置图标），回车提交。
func logPathField(value *ui.Signal[string], placeholder string, onSubmit func()) ui.Element {
	return ui.Row().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(32), s.Radius(8), s.Background(colSurface),
		s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(0, 8), s.Gap(6), s.Align(s.Center))).Children(func() {
		icon("folder", 14, colTextMuted)
		ui.TextInput(value).Placeholder(placeholder).OnSubmit(onSubmit).
			Style(s.Of(monoSt, s.Grow(1), s.MinWidth(0), s.Height(28), s.Padding(0), s.BorderWidth(0), s.FontSize(12),
				s.Background(s.Transparent), s.TextColor(colText)))
	})
}

// logLevelPill 级别胶囊：圆点 + 文本，与状态胶囊一致的圆润外形。
func logLevelPill(level string) ui.Element {
	fg, bg, dot := colWarningText, colWarningSoft, colWarningText
	if level == "ERROR" {
		fg, bg, dot = colDangerText, colDangerSoft, colDangerText
	}
	return ui.Row().Style(s.Of(s.Padding(3, 8), s.Radius(999), s.Background(bg), s.Align(s.Center), s.Gap(5),
		s.Shrink(0))).Children(func() {
		ui.Box().Style(s.Of(s.Width(6), s.Height(6), s.Radius(999), s.Background(dot)))
		ui.Text(level).Style(s.Of(s.FontSize(11), s.FontWeight(s.Medium), s.TextColor(fg), s.NoWrap(true)))
	})
}

func projectLogView(a *App, panel ui.Element, server, initialDir, initialFile string, source projectLogSource) {
	dir, current := ui.NewSignal(initialDir), ui.NewSignal(initialDir)
	files := ui.NewSignalFunc([]FileItem{}, nil)
	fileSearch := ui.NewSignal("")
	selected, lines := ui.NewSignal(initialFile), ui.NewSignal("2000")
	loading, analyzing := ui.NewSignal(true), ui.NewSignal(false)
	dirError, analysisError := ui.NewSignal(""), ui.NewSignal("")
	report := ui.NewSignal[*terminal.LogAnalysisResult](nil)
	stamp := ui.NewSignal("")
	// 筛选/排序/派生的展示列表必须建在 ui.Dynamic 之外：Dynamic 重跑时会重建
	// 其内部新建的信号，导致点击筛选后被重置。
	level, keyword := ui.NewSignal(""), ui.NewSignal("")
	sortSig := ui.NewSignal(ui.SortOrder{Column: "出现次数", Descending: true})
	shown := ui.NewMemoFunc(func() []terminal.LogAnalysisItem {
		r := report.Get()
		if r == nil {
			return nil
		}
		return filterLogIssues(r.Items, level.Get(), keyword.Get(), sortSig.Get())
	}, nil)
	size := panel.Size()
	compact := func() bool { w := size.Get().Width; return w > 0 && w < 900 }
	page := ui.NewSignal(0)
	closed := false
	var request int
	ui.OnCleanup(func() { closed = true })
	browse := func(p string) {
		if closed {
			return
		}
		p = strings.TrimSpace(p)
		if p == "" {
			p = "/"
		}
		if !path.IsAbs(p) {
			p = path.Join(current.Peek(), p)
		}
		request++
		id := request
		loading.Set(true)
		dirError.Set("")
		dir.Set(p)
		go func() {
			resolved, entries, err := source.browse(p)
			a.schedule(func() {
				if closed || id != request {
					return
				}
				loading.Set(false)
				if err != nil {
					dirError.Set(err.Error())
					return
				}
				if resolved == "" {
					resolved = p
				}
				current.Set(resolved)
				dir.Set(resolved)
				files.Set(entries)
				fileSearch.Set("")
			})
		}()
	}
	enter := func() { browse(dir.Peek()) }
	run := func() {
		if closed || analyzing.Peek() {
			return
		}
		file := strings.TrimSpace(selected.Peek())
		if file == "" {
			toast("请选择日志文件或输入文件路径")
			return
		}
		n, err := logLineLimit(lines.Peek())
		if err != nil {
			toastError(err)
			return
		}
		if !path.IsAbs(file) {
			file = path.Join(current.Peek(), file)
		}
		selected.Set(file)
		lines.Set(strconv.Itoa(n))
		analyzing.Set(true)
		analysisError.Set("")
		report.Set(nil)
		go func() {
			result, err := source.analyze(file, n)
			a.schedule(func() {
				if closed {
					return
				}
				analyzing.Set(false)
				if selected.Peek() != file || lines.Peek() != strconv.Itoa(n) {
					return
				}
				if err != nil {
					analysisError.Set(err.Error())
					return
				}
				if result.File == "" {
					result.File = file
				}
				result.Lines = n
				stamp.Set(time.Now().Format("15:04:05"))
				report.Set(&result)
			})
		}()
	}
	choose := func(f FileItem) {
		if f.IsDir {
			browse(f.Path)
			return
		}
		if analyzing.Peek() {
			return
		}
		changed := selected.Peek() != f.Path
		selected.Set(f.Path)
		analysisError.Set("")
		if changed && report.Peek() != nil {
			// 切换文件后旧结果不再对应当前选择，清空预览。
			report.Set(nil)
		}
		if compact() {
			page.Set(1)
		}
	}
	stepLines := func(delta int) {
		n, err := strconv.Atoi(strings.TrimSpace(lines.Peek()))
		if err != nil {
			n = 2000
		}
		n = max(1, min(20000, n+delta))
		lines.Set(strconv.Itoa(n))
	}
	filtered := ui.NewMemoFunc(func() []FileItem {
		q := strings.ToLower(strings.TrimSpace(fileSearch.Get()))
		if q == "" {
			return files.Get()
		}
		var result []FileItem
		for _, f := range files.Get() {
			if strings.Contains(strings.ToLower(f.Name), q) {
				result = append(result, f)
			}
		}
		return result
	}, nil)
	browser := func() {
		width := s.Width(324)
		if compact() {
			width = s.Width(s.Fill)
		}
		ui.Column().Style(s.Of(width, s.Height(s.Fill), s.MinHeight(0), s.Radius(10), s.Overflow(s.Clip),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSidebar))).Children(func() {
			// 面板头：图标 + 标题 + 数量 + 导航按钮
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8), s.Align(s.Center), s.Shrink(0),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
				ui.Text("日志文件").Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
				ui.Dynamic(func() {
					if loading.Get() || dirError.Get() != "" {
						return
					}
					ui.Box().Style(s.Of(s.Padding(2, 7), s.Radius(999), s.Background(colMuted), s.Align(s.Center),
						s.Justify(s.Center))).Children(func() {
						ui.Textf("%d 项", len(filtered.Get())).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted)))
					})
				})
				ui.Spacer()
				fileNavButton("back", "上级目录", func() {
					p := normRemoteDir(current.Peek())
					if p != "/" {
						browse(path.Dir(p))
					}
				})
				fileNavButton("refresh", "刷新目录", func() { browse(current.Peek()) })
			})
			// 导航与筛选
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12, 10, 12), s.Gap(8), s.Shrink(0))).Children(func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Align(s.Center))).Children(func() {
					ui.TextInput(dir).OnSubmit(enter).Placeholder("输入目录路径").
						Style(s.Of(monoSt, s.Grow(1), s.MinWidth(0), s.Height(32), s.Padding(0, 10), s.Radius(8),
							s.FontSize(12), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder)))
					dlgDefaultButton("进入", enter).Style(s.Of(s.Padding(0, 12), s.Shrink(0)))
				})
				logSearchBox(fileSearch, "筛选文件名")
			})
			// 文件列表
			ui.Dynamic(func() {
				if loading.Get() {
					logSkeleton("正在读取目录…")
					return
				}
				if dirError.Get() != "" {
					logNotice("warning", "目录读取失败", dirError.Get(), func() { dlgDefaultButton("重试", enter) })
					return
				}
				list := filtered.Get()
				if len(list) == 0 {
					if len(files.Get()) == 0 {
						logNotice("folder", "目录为空", "当前目录下没有文件或子目录。", nil)
					} else {
						logNotice("search", "未找到匹配文件", "无匹配「"+fileSearch.Get()+"」的文件。",
							func() { dlgDefaultButton("清除筛选", func() { fileSearch.Set("") }) })
					}
					return
				}
				ui.List(list, func(f FileItem) string { return f.Path }, func(f FileItem, _ ui.ListRow) {
					active := func() bool { return selected.Get() == f.Path }
					ui.Row().Label(f.Name).Style(s.Of(s.Width(s.Fill), s.Height(40), s.Radius(7), s.Padding(0, 8),
						s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(colSidebarHover)),
						s.Dynamic(func() s.Attr {
							if active() {
								return s.Of(s.Background(colAccentSoft),
									s.BorderWidth(1), s.BorderColor(colAccent))
							}
							return s.Of(s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Transparent))
						}))).OnClick(func() { choose(f) }).Children(func() {
						remoteFileIcon(f)
						ui.Text(f.Name).Style(s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13),
							s.Dynamic(func() s.Attr {
								if active() {
									return s.Of(s.TextColor(colAccentHover), s.FontWeight(s.Medium))
								}
								return s.TextColor(colText)
							}))).Tooltip(strings.TrimSpace(f.Path + "  " + f.ModTime))
						if f.IsDir {
							drawerGlyph(iconChevronRightSVG, 14, colTextMuted)
						} else {
							ui.Text(formatSize(f.Size)).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.NoWrap(true)))
						}
					})
				}).RowHeight(42).Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(0, 8, 0, 8),
					s.Background(s.Transparent))).OnActivate(choose)
			})
			// 底部统计
			ui.Dynamic(func() {
				if loading.Get() || dirError.Get() != "" {
					return
				}
				var total int64
				for _, f := range filtered.Get() {
					if !f.IsDir {
						total += f.Size
					}
				}
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Align(s.Center), s.Gap(8), s.Shrink(0),
					s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
					ui.Textf("共 %d 项", len(filtered.Get())).Style(subtleSt)
					ui.Spacer()
					if total > 0 {
						ui.Text("文件合计 " + formatSize(total)).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted)))
					}
				})
			})
		})
	}
	results := func() {
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0), s.Gap(12))).Children(func() {
			// 操作卡片
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Padding(12, 14), s.Radius(10), s.BorderWidth(1),
				s.BorderColor(colBorder), s.Background(colSidebar), s.Shrink(0))).Children(func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center))).Children(func() {
					logIconTile("data-analysis", 28, 16, drawerGreen, colAccentSoft)
					ui.Column().Style(s.Of(s.Gap(1), s.MinWidth(0), s.Grow(1))).Children(func() {
						ui.Text("日志分析").Style(s.Of(s.FontSize(14), s.TextColor(colText), s.FontWeight(s.Semibold)))
						ui.Text("按相同的 ERROR 和 WARN 消息合并统计").Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.SingleLine(true)))
					})
				})
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
					ui.Row().Style(s.Of(s.Grow(1), s.MinWidth(140), s.Height(32), s.Radius(8), s.Background(colSurface),
						s.BorderWidth(1), s.BorderColor(colBorder), s.Padding(0, 8), s.Gap(6), s.Align(s.Center))).Children(func() {
						icon("document", 14, colTextMuted)
						ui.TextInput(selected).Placeholder("选择左侧文件或输入日志路径").OnSubmit(run).
							Style(s.Of(monoSt, s.Grow(1), s.MinWidth(0), s.Height(28), s.Padding(0), s.BorderWidth(0),
								s.FontSize(12), s.Background(s.Transparent), s.TextColor(colText))).Disabled(analyzing.Get)
					})
					ui.Text("最近").Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.NoWrap(true)))
					// 行数步进器（参考 el-input-number：− 输入框 +）
					ui.Row().Style(s.Of(s.Height(32), s.Radius(8), s.Background(colSurface), s.BorderWidth(1),
						s.BorderColor(colBorder), s.Align(s.Center), s.Overflow(s.Clip), s.Shrink(0))).Children(func() {
						logStepButton("-", "减少 100 行", func() bool { return analyzing.Get() }, func() { stepLines(-100) })
						ui.TextInput(lines).OnSubmit(run).Style(s.Of(s.Width(66), s.Height(30), s.Padding(0),
							s.BorderWidth(0, 1, 0, 1), s.BorderColor(colBorder), s.FontSize(12), s.TextAlign(s.Center),
							s.Background(s.Transparent), s.TextColor(colText))).Disabled(analyzing.Get)
						logStepButton("+", "增加 100 行", func() bool { return analyzing.Get() }, func() { stepLines(100) })
					})
					ui.Text("行").Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.NoWrap(true)))
					ui.Show(analyzing.Get, func() { ui.Spinner() })
					dlgPrimaryButton("分析", run).Disabled(func() bool {
						return analyzing.Get() || strings.TrimSpace(selected.Get()) == ""
					})
				})
			})
			dlgTableWrap(func() {
				ui.Dynamic(func() {
					if analyzing.Get() {
						logSkeleton("正在分析日志…")
						return
					}
					if analysisError.Get() != "" {
						logNotice("warning", "分析失败", analysisError.Get(), func() { dlgDefaultButton("重新分析", run) })
						return
					}
					r := report.Get()
					if r == nil {
						if strings.TrimSpace(selected.Get()) == "" {
							logNotice("data-analysis", "选择要分析的日志", "在左侧选择远程文件，或直接输入路径；最多读取最近 20000 行，并统计 ERROR / WARN。", nil)
						} else {
							logNotice("document", "准备分析", selected.Get(), func() { dlgPrimaryButton("开始分析", run) })
						}
						return
					}
					logReportView(a, r, stamp.Get(), shown, level, keyword, sortSig)
				})
			})
		})
	}
	panel.Style(toolDialogPanelStyle())
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Shrink(0), s.Padding(0, 56, 0, 20), s.Gap(10),
		s.Align(s.Center), s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
		logIconTile("data-analysis", 28, 16, drawerGreen, colAccentSoft)
		ui.Text("项目日志").Style(titleSt)
		if server != "" {
			ui.Row().Style(s.Of(s.Padding(3, 9), s.Radius(999), s.Background(colMuted), s.Gap(5), s.Align(s.Center),
				s.Shrink(1), s.MinWidth(0))).Children(func() {
				icon("connection", 11, colTextMuted)
				ui.Text(server).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true), s.MinWidth(0))).Tooltip(server)
			})
		}
		ui.Spacer()
		ui.Show(compact, func() { segmentedTabs(page, []string{"文件", "分析结果"}) })
	})
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(14, 16), s.Gap(14))).Children(func() {
		ui.Show(func() bool { return !compact() || page.Get() == 0 }, browser)
		ui.Show(func() bool { return !compact() || page.Get() == 1 }, results)
	})
	openLoad(enter)
}

// logStepButton 行数步进按钮（32 高，方正无圆角，贴合输入框两端）。
func logStepButton(label, tip string, disabled func() bool, onClick func()) ui.Element {
	hover := ui.NewSignal(false)
	return ui.Box().Label(tip).Tooltip(tip).Disabled(disabled).Style(s.Of(s.Width(28), s.Height(30), s.Shrink(0),
		s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Background(s.Transparent),
		s.Dynamic(func() s.Attr {
			if hover.Get() {
				return s.Background(colSidebarHover)
			}
			return s.Background(s.Transparent)
		}))).OnHover(hover.Set).OnClick(onClick).Children(func() {
		ui.Text(label).Style(s.Of(s.FontSize(14), s.TextColor(colTextMuted)))
	})
}

// logSkeleton 加载骨架：转圈 + 若干占位条。
func logSkeleton(text string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(14), s.Gap(14))).Children(func() {
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center))).Children(func() {
			ui.Spinner()
			ui.Text(text).Style(subtleSt)
		})
		for i := 0; i < 5; i++ {
			ui.Row().Style(s.Of(s.Gap(12), s.Align(s.Center))).Children(func() {
				servicePlaceholder(float32(56+i%2*10), 20, false)
				servicePlaceholder(0, 14, true)
				servicePlaceholder(44, 14, false)
			})
		}
	})
}

func logNotice(symbol, title, detail string, actions func()) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center),
		s.Padding(18), s.Gap(12))).Children(func() {
		fg, bg := drawerGreen, colAccentSoft
		if symbol == "warning" {
			fg, bg = colDangerText, colDangerSoft
		}
		ui.Box().Style(s.Of(s.Width(48), s.Height(48), s.Radius(14), s.Align(s.Center), s.Justify(s.Center), s.Background(bg))).Children(func() { icon(symbol, 24, fg) })
		ui.Text(title).Style(s.Of(s.FontSize(15), s.FontWeight(s.Semibold), s.TextColor(colText)))
		if detail != "" {
			ui.Text(detail).Style(s.Of(subtleSt, s.MaxWidth(s.Percent(88)), s.TextAlign(s.Center), s.LineHeight(1.5))).Tooltip(detail)
		}
		if actions != nil {
			actions()
		}
	})
}

func filterLogIssues(items []terminal.LogAnalysisItem, level, keyword string, order ui.SortOrder) []terminal.LogAnalysisItem {
	q := strings.ToLower(strings.TrimSpace(keyword))
	var out []terminal.LogAnalysisItem
	for _, item := range items {
		if level != "" && item.Level != level {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(item.Message), q) {
			continue
		}
		out = append(out, item)
	}
	if order.Column != "" {
		slices.SortStableFunc(out, func(a, b terminal.LogAnalysisItem) int {
			d := a.Count - b.Count
			if order.Column == "级别" {
				d = strings.Compare(a.Level, b.Level)
			}
			if order.Descending {
				return -d
			}
			return d
		})
	}
	return out
}

func logReportView(a *App, r *terminal.LogAnalysisResult, stamp string,
	shown *ui.Memo[[]terminal.LogAnalysisItem], level, keyword *ui.Signal[string], sort *ui.Signal[ui.SortOrder]) {
	counts := map[string]int{}
	for _, v := range r.Items {
		counts[v.Level] += v.Count
		counts[""] += v.Count
	}
	// 结果头：文件名、行数、时间与复制
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 14), s.Align(s.Center), s.Gap(8), s.Shrink(0),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
		ui.Text("分析结果").Style(s.Of(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(colTextMuted)))
		ui.Text(path.Base(r.File)).Style(s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13),
			s.FontWeight(s.Medium), s.TextColor(colText))).Tooltip(r.File)
		copyChip(a, r.File)
		ui.Textf("最近 %d 行  ·  %s", r.Lines, stamp).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.NoWrap(true)))
	})
	if len(r.Items) == 0 {
		logNotice("check", "未匹配到错误或警告", "仅统计带时间戳的 Spring 格式 ERROR 和 WARN 日志。", nil)
		return
	}
	// 筛选行：级别胶囊（带计数）+ 搜索
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(10, 14), s.Align(s.Center), s.Wrap(true), s.Shrink(0))).Children(func() {
		for _, key := range []string{"", "ERROR", "WARN"} {
			title, kind := key, btnDefault
			switch key {
			case "":
				title = "全部"
			case "ERROR":
				kind = btnDanger
			case "WARN":
				kind = btnWarning
			}
			c := buttonColors[kind]
			if key == "" {
				c = buttonColors[btnSuccess]
			}
			serviceStateFilterChip(title, level, key, func() int { return counts[key] }, c.text, c.fill, c.border).
				Label("筛选日志级别：" + title)
		}
		logSearchBox(keyword, "搜索消息内容")
	})
	ui.Show(func() bool { return len(shown.Get()) == 0 }, func() {
		logNotice("search", "无匹配消息", "当前筛选条件下没有匹配的日志消息。", func() {
			dlgDefaultButton("清除筛选", func() { level.Set(""); keyword.Set("") })
		})
	}, func() {
		maxCount := 1
		for _, v := range r.Items {
			if v.Count > maxCount {
				maxCount = v.Count
			}
		}
		ui.Table(shown, func(v terminal.LogAnalysisItem) string { return v.Level + "\x00" + v.Message }, []ui.TableColumn{
			{Title: "级别", Width: 92, Sortable: true},
			{Title: "消息内容", Width: 0},
			{Title: "出现次数", Width: 150, Align: s.End, Sortable: true},
			{Title: "操作", Width: 96, Align: s.Center},
		}, func(v terminal.LogAnalysisItem, col int) {
			switch col {
			case 0:
				logLevelTag(v.Level)
			case 1:
				ui.Text(strings.Join(strings.Fields(v.Message), " ")).Style(s.Of(s.TextColor(colText), s.FontSize(13),
					s.NoWrap(false), s.MaxLines(2), s.LineHeight(1.45), s.Cursor(s.CursorPointer))).
					Tooltip(v.Message).OnClick(func() { logMessageDetail(v) })
			case 2:
				ratio := float32(v.Count) * 100 / float32(maxCount)
				if ratio < 5 {
					ratio = 5
				}
				bar := colDangerText
				if v.Level != "ERROR" {
					bar = colWarningText
				}
				ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Justify(s.End))).Children(func() {
					ui.Box().Style(s.Of(s.Width(52), s.Height(4), s.Radius(2), s.Background(colMuted), s.Shrink(0))).Children(func() {
						ui.Box().Style(s.Of(s.Width(s.Percent(ratio)), s.Height(4), s.Radius(2), s.Background(bar)))
					})
					ui.Textf("%d", v.Count).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText), s.NoWrap(true)))
				})
			case 3:
				ui.Row().Style(s.Of(s.Align(s.Center), s.Justify(s.Center), s.Gap(6))).Children(func() {
					listButton("详情", btnDefault, func() { logMessageDetail(v) })
					copyChip(a, v.Message)
				})
			}
		}).Sort(sort).RowHeight(52).Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).OnActivate(logMessageDetail).Label("日志分析")
	})
	// 底部汇总
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Padding(10, 14), s.Gap(8), s.Background(colSidebar),
		s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
		ui.Text(func() string {
			n := 0
			list := shown.Get()
			for _, v := range list {
				n += v.Count
			}
			return fmt.Sprintf("%d 种消息，共出现 %d 次", len(list), n)
		}).Style(subtleSt)
		ui.Spacer()
		actionButton("复制筛选结果", btnDefault, btnToolbar, func() {
			var b strings.Builder
			for _, v := range shown.Peek() {
				fmt.Fprintf(&b, "%s  ×%d  %s\n", v.Level, v.Count, v.Message)
			}
			ui.Current().WriteClipboard(b.String())
			toast("已复制筛选结果")
		}).Disabled(func() bool { return len(shown.Get()) == 0 })
	})
}

func logLevelTag(level string) {
	if level == "ERROR" {
		dlgTag(level, colDangerText, colDangerSoft)
	} else {
		dlgTag(level, colWarningText, colWarningSoft)
	}
}

// logMessageDetail 消息详情窗口：展示完整多行消息并可复制。
func logMessageDetail(v terminal.LogAnalysisItem) {
	open := ui.NewSignal(true)
	boundedDialog(open, "消息详情", 720, textDialogHeight(v.Message, 208, 580), func() {
		ui.Row().Style(s.Of(s.Align(s.Center), s.Gap(10), s.Shrink(0))).Children(func() {
			logLevelPill(v.Level)
			ui.Box().Style(s.Of(s.Padding(3, 9), s.Radius(999), s.Background(colMuted), s.Align(s.Center))).Children(func() {
				ui.Textf("出现 %d 次", v.Count).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted)))
			})
		})
		ui.TextArea(ui.NewSignal(v.Message)).ReadOnly(true).Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(84),
			s.Font("Consolas, monospace"), s.FontSize(13), s.Padding(12), s.Radius(8),
			s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder), s.TextColor(colText), s.LineHeight(1.55)))
	}, func() {
		dlgPrimaryButton("复制消息", func() { ui.Current().WriteClipboard(v.Message); toast("已复制") })
	})
}
