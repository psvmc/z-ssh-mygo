package appui

import (
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// normRemoteDir 复刻参考项目 utils/format.js 的 normRemoteDir。
func normRemoteDir(p string) string {
	v := strings.TrimRight(strings.TrimSpace(p), "/")
	if v == "" {
		return "/"
	}
	return v
}

// joinRemotePath 复刻 utils/migrateCommand.js 的 joinRemotePath。
func joinRemotePath(dir, name string) string {
	base := strings.TrimLeft(strings.TrimSpace(name), "/")
	d := normRemoteDir(dir)
	if base == "" {
		return d
	}
	if d == "/" {
		return "/" + base
	}
	return d + "/" + base
}

// isRemoteSubPath 复刻 utils/migrateCommand.js 的 isRemoteSubPath。
func isRemoteSubPath(parent, child string) bool {
	p, c := normRemoteDir(parent), normRemoteDir(child)
	if p == c {
		return true
	}
	if p == "/" {
		return strings.HasPrefix(c, "/")
	}
	return strings.HasPrefix(c, p+"/")
}

// shellQuotePath 复刻 utils/scpCommand.js 的 shellQuote。
func shellQuotePath(v string) string { return "'" + strings.ReplaceAll(v, "'", `'"'"'`) + "'" }

// sortFileItems 复刻参考项目：文件夹在前，同类按名称本地化排序；skipLink 时排除软链接。
func sortFileItems(list []FileItem, skipLink bool) []FileItem {
	out := make([]FileItem, 0, len(list))
	for _, f := range list {
		if skipLink && f.IsSymlink {
			continue
		}
		out = append(out, f)
	}
	zh := collate.New(language.Chinese)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsDir != out[j].IsDir {
			return out[i].IsDir
		}
		return zh.CompareString(out[i].Name, out[j].Name) < 0
	})
	return out
}

// checkBoxBox 复刻 el-checkbox 的方框：未选白底、选中/半选绿底。
func checkBoxBox(on, mixed func() bool) ui.Element {
	return ui.Box().Style(s.Of(s.Width(14), s.Height(14), s.Radius(3), s.Shrink(0),
		s.Align(s.Center), s.Justify(s.Center), s.BorderWidth(1), s.Cursor(s.CursorPointer),
		s.Dynamic(func() s.Attr {
			if on() || mixed() {
				return s.Of(s.Background(colAccent), s.BorderColor(colAccent))
			}
			return s.Of(s.Background(colSurface), s.BorderColor(colBorder))
		}))).Children(func() {
		ui.Show(on, func() { icon("check", 10, colAccentWhite) })
		ui.Show(func() bool { return mixed() && !on() }, func() {
			ui.Box().Style(s.Of(s.Width(8), s.Height(2), s.Radius(1), s.Background(colAccentWhite)))
		})
	})
}

// monoSt 复刻参考项目路径等宽字体。
var monoSt = s.Of(s.Font("Consolas, ui-monospace, Cascadia Code, monospace"))

// remoteBrowser 复刻 MigrateBrowserPanel.vue：远程目录浏览面板。
// pickDir 为 true 时只列出文件夹（目标目录模式）；pickFile 非空时为「选择文件」模式
// （文件行显示 选择/已选 按钮），否则为多选模式（复选框 + 全选行）。
type remoteBrowser struct {
	app         *App
	sid         *ui.Signal[string]
	title       string
	pickDir     bool
	selectedDir *ui.Signal[string]
	accent      bool
	allowNew    bool
	noSession   string
	skipLink    bool
	pickFile    func(FileItem)
	isPicked    func(string) bool
	// pickAny 为 true 时文件夹行也显示「选择」按钮，进入目录改为双击（软链接目标选择）。
	pickAny bool
	busy    *ui.Signal[bool]
	path    *ui.Signal[string]
	input   *ui.Signal[string]
	files   *ui.Signal[[]FileItem]
	checked *ui.Signal[map[string]bool]
	loading *ui.Signal[bool]
	extra   func()
	seq     int
}

func newRemoteBrowser(app *App, sid *ui.Signal[string], title string, pickDir, accent bool) *remoteBrowser {
	return &remoteBrowser{
		app: app, sid: sid, title: title, pickDir: pickDir, accent: accent,
		noSession: "请先选择服务器", skipLink: true,
		busy:    ui.NewSignal(false),
		path:    ui.NewSignal(""),
		input:   ui.NewSignal(""),
		files:   ui.NewSignalFunc([]FileItem{}, nil),
		checked: ui.NewSignalFunc(map[string]bool{}, nil),
		loading: ui.NewSignal(false),
	}
}

// load 加载目录；target 为空时使用当前路径。
func (b *remoteBrowser) load(target string) {
	if target == "" {
		target = b.path.Peek()
	}
	b.loadDir(target, false)
}

type remoteListing struct {
	Path  string     `json:"path"`
	Files []FileItem `json:"files"`
}

func readRemoteDir(sid, target string, fallbackHome bool, get func(string, any) error) (remoteListing, error) {
	read := func(dir string) (remoteListing, error) {
		var result remoteListing
		err := get(withQuery("/api/ssh/files", map[string]string{"session_id": sid, "path": dir}), &result)
		return result, err
	}
	result, err := read(target)
	if err != nil && fallbackHome && target != "" {
		// ListDir 以空路径读取 SSH 登录用户的主目录，直接使用其返回的路径和文件列表。
		return read("")
	}
	return result, err
}

func (b *remoteBrowser) loadDir(target string, fallbackHome bool) {
	sid := b.sid.Peek()
	if sid == "" {
		b.files.Set(nil)
		return
	}
	b.seq++
	id := b.seq
	b.loading.Set(true)
	go func() {
		resp, err := readRemoteDir(sid, target, fallbackHome, b.app.Client.Get)
		b.app.schedule(func() {
			if id != b.seq {
				return
			}
			b.loading.Set(false)
			if err != nil {
				toastError(err)
				return
			}
			newPath := resp.Path
			if newPath == "" {
				newPath = target
			}
			if newPath == "" {
				newPath = "/"
			}
			prev := normRemoteDir(b.path.Peek())
			list := sortFileItems(resp.Files, b.skipLink)
			if b.pickDir {
				dirs := list[:0]
				for _, f := range list {
					if f.IsDir {
						dirs = append(dirs, f)
					}
				}
				list = dirs
			}
			b.files.Set(list)
			if b.selectedDir != nil {
				b.selectedDir.Set("")
			}
			b.path.Set(newPath)
			b.input.Set(newPath)
			if !b.pickDir {
				if normRemoteDir(newPath) != prev {
					b.checked.Set(map[string]bool{})
				} else {
					keep := map[string]bool{}
					for _, f := range list {
						if b.checked.Peek()[f.Path] {
							keep[f.Path] = true
						}
					}
					b.checked.Set(keep)
				}
			}
		})
	}()
}

// enterParent 进入上级目录。
func (b *remoteBrowser) enterParent() {
	p := normRemoteDir(b.path.Peek())
	if p == "/" {
		return
	}
	b.load(path.Dir(p))
}

// navigateInput 按输入框内容跳转，失败时还原。
func (b *remoteBrowser) navigateInput() {
	target := strings.TrimSpace(b.input.Peek())
	if target == "" {
		b.input.Set(b.path.Peek())
		return
	}
	b.load(target)
}

// checkedItems 返回已选条目（按列表顺序）。
func (b *remoteBrowser) checkedItems() []FileItem {
	sel := b.checked.Peek()
	var out []FileItem
	for _, f := range b.files.Peek() {
		if sel[f.Path] {
			out = append(out, f)
		}
	}
	return out
}

// checkedPaths 返回已选路径。
func (b *remoteBrowser) checkedPaths() []string {
	var out []string
	for _, f := range b.checkedItems() {
		out = append(out, f.Path)
	}
	return out
}

// view 渲染面板：标题+路径、可选服务器行、导航行、列表区。
func (b *remoteBrowser) view() {
	bg := colSurface
	if b.accent {
		bg = colSidebar
	}
	ui.Column().Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill), s.MinHeight(0), s.Radius(10),
		s.Overflow(s.Clip), s.Background(bg), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
		// 面板头：标题 + 当前路径
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12, 8, 12), s.Gap(4), s.Shrink(0))).Children(func() {
			if b.pickAny {
				symlinkSection("2", b.title)
				ui.Text("可选择文件或文件夹，双击进入目录").Style(subtleSt, s.FontSize(12))
				return
			}
			ui.Text(b.title).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
			ui.Text(func() string {
				if v := b.path.Get(); v != "" {
					return v
				}
				return "—"
			}).Style(s.Of(monoSt, s.FontSize(12), s.SingleLine(true), s.Width(s.Fill), s.Dynamic(func() s.Attr {
				if b.accent {
					return s.Of(s.TextColor(colAccentHover), s.FontWeight(s.Medium))
				}
				return s.TextColor(colTextMuted)
			}))).Tooltip(func() string { return b.path.Get() })
		})
		if b.extra != nil {
			b.extra()
		}
		// 导航行：上级 / 路径输入 / 新建文件夹 / 刷新
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Align(s.Center),
			s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			ui.Box().Style(s.Of(s.Width(28), s.Height(28), s.Radius(6), s.Shrink(0), s.Align(s.Center),
				s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Background(colSurface),
				s.BorderWidth(1), s.BorderColor(colBorder))).Tooltip("上级目录").
				Disabled(func() bool { return b.loading.Get() || normRemoteDir(b.path.Get()) == "/" }).
				OnClick(func() { b.enterParent() }).Children(func() { icon("back", 14, colTextMuted) })
			ui.TextInput(b.input).Placeholder("输入路径，按 Enter 进入").
				OnSubmit(func() { b.navigateInput() }).
				Style(s.Of(monoSt, s.Grow(1), s.MinWidth(0), s.Height(28), s.Padding(0, 8), s.Radius(6),
					s.FontSize(11), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder)))
			if b.allowNew {
				b.navIconButton("folder-add", "新建文件夹", func() bool { return b.loading.Get() || b.path.Get() == "" }, b.createDir)
			}
			b.navIconButton("refresh", "刷新", func() bool { return b.sid.Get() == "" }, func() { b.load("") })
		})
		// 列表区
		ui.Show(func() bool { return b.sid.Get() == "" }, func() {
			browseEmpty(func() string {
				if b.busy.Get() {
					return "正在连接服务器…"
				}
				return b.noSession
			})
		}, func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
				if !b.pickDir && b.pickFile == nil {
					b.selectAllRow()
				}
				ui.Show(func() bool { return b.loading.Get() }, func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(8))).Children(func() {
						ui.Spinner()
						ui.Text("加载中…").Style(subtleSt)
					})
				}, func() {
					ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(8))).Children(func() {
						ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(4))).Children(func() {
							ui.Show(func() bool { return len(b.files.Get()) == 0 }, func() {
								browseEmpty(func() string {
									if b.pickDir {
										return "无子文件夹，可使用当前目录作为目标"
									}
									return "当前目录为空"
								})
							}, func() {
								ui.For(ui.NewMemoFunc(func() []FileItem { return b.files.Get() }, nil),
									func(f FileItem) string { return f.Key() }, func(f FileItem) { b.itemRow(f) })
							})
						})
					})
				})
			})
		})
	})
}

// navIconButton 28×28 的导航图标按钮。
func (b *remoteBrowser) navIconButton(iconName, tip string, disabled func() bool, onClick func()) {
	ui.Box().Style(s.Of(s.Width(28), s.Height(28), s.Radius(6), s.Shrink(0), s.Align(s.Center),
		s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Background(colSurface),
		s.BorderWidth(1), s.BorderColor(colBorder))).Tooltip(tip).Disabled(disabled).OnClick(onClick).
		Children(func() {
			ui.Show(func() bool { return iconName == "refresh" && b.loading.Get() }, func() { ui.Spinner() },
				func() { icon(iconName, 14, colTextMuted) })
		})
}

// createDir 在当前目录新建文件夹（参考 createMigrateTargetDir）。
func (b *remoteBrowser) createDir() {
	sid, dir := b.sid.Peek(), b.path.Peek()
	if sid == "" || dir == "" {
		return
	}
	name := ui.NewSignal("")
	open := ui.NewSignal(true)
	dialogFrame(open, "新建文件夹", pxW(420), 0, func() {
		ui.Text("请输入文件夹名称").Style(labelSt)
		ui.TextInput(name).Placeholder("例如 my-folder").Style(inputSt)
	}, func() {
		dlgDefaultButton("取消", func() { open.Set(false) })
		dlgPrimaryButton("创建", func() {
			v := strings.TrimSpace(name.Peek())
			if v == "" || strings.ContainsAny(v, "/\\") {
				toast("名称不能为空且不能包含 /")
				return
			}
			open.Set(false)
			go func() {
				err := b.app.Client.Post(withQuery("/api/ssh/create", map[string]string{
					"session_id": sid, "dir": dir, "name": v, "type": "dir",
				}), nil, nil)
				b.app.schedule(func() {
					if err != nil {
						toastError(err)
						return
					}
					toast("创建成功")
					b.load(dir)
				})
			}()
		})
	})
}

// selectAllRow 复刻 .file-migrate-toolbar：全选（n 项）+ 已选 m 项。
func (b *remoteBrowser) selectAllRow() {
	state := func() (bool, bool) {
		total := len(b.files.Get())
		n := len(b.checked.Get())
		return total > 0 && n == total, n > 0 && n < total
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Align(s.Center), s.Justify(s.SpaceBetween),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
		ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer))).OnClick(func() {
			on, _ := state()
			if on {
				b.checked.Set(map[string]bool{})
				return
			}
			all := map[string]bool{}
			for _, f := range b.files.Peek() {
				all[f.Path] = true
			}
			b.checked.Set(all)
		}).Children(func() {
			checkBoxBox(func() bool { on, _ := state(); return on }, func() bool { _, mixed := state(); return mixed })
			ui.Text(func() string { return fmt.Sprintf("全选（%d 项）", len(b.files.Get())) }).
				Style(s.Of(s.FontSize(13), s.TextColor(colText)))
		})
		ui.Text(func() string { return fmt.Sprintf("已选 %d 项", len(b.checked.Get())) }).Style(subtleSt)
	})
}

// itemRow 单条文件/文件夹行。
func (b *remoteBrowser) itemRow(f FileItem) {
	if b.selectedDir != nil {
		selected := func() bool { return b.selectedDir.Get() == f.Path }
		ui.Row().Style(s.Of(s.Width(s.Fill), s.MinHeight(38), s.Padding(5, 10), s.Gap(8), s.Align(s.Center),
			s.Radius(6), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
				if selected() {
					return s.Background(colAccentSoft)
				}
				return s.Background(s.Transparent)
			}))).OnClick(func() {
			if selected() {
				b.selectedDir.Set("")
			} else {
				b.selectedDir.Set(f.Path)
			}
		}).OnPointer(func(e ui.PointerEvent) {
			if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
				b.load(f.Path)
			}
		}).Children(func() {
			icon("folder-open", 15, colAccentHover)
			ui.Text(f.Name).Style(s.FontSize(13), s.TextColor(colText), s.Grow(1), s.MinWidth(0), s.SingleLine(true))
			ui.Show(selected, func() { drawerGlyph(iconCheckSVG, 16, colAccentHover) })
			listButton("进入", btnDefault, func() { b.load(f.Path) }).Style(s.MinHeight(26), s.FontSize(12), s.Padding(0, 10))
		})
		return
	}
	if b.pickDir {
		ui.Row().Style(s.Of(s.Width(s.Fill), s.MinHeight(38), s.Padding(8, 10), s.Gap(8), s.Align(s.Center),
			s.Radius(6), s.Cursor(s.CursorPointer), s.Background(s.Transparent))).
			OnClick(func() { b.load(f.Path) }).Children(func() {
			icon("folder-open", 15, colAccentHover)
			ui.Text(f.Name).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
		})
		return
	}
	if b.pickFile != nil {
		// 批量替换单击进入目录，软连接目标选择双击进入目录。
		picked := func() bool { return b.isPicked(f.Path) }
		row := ui.Row().Style(s.Of(s.Width(s.Fill), s.MinHeight(38), s.Padding(6, 8), s.Gap(8), s.Align(s.Center),
			s.Radius(6), s.Background(s.Transparent), s.Dynamic(func() s.Attr {
				if picked() {
					return s.Of(s.Background(colAccentSoft), s.BorderWidth(1), s.BorderColor(colAccent))
				}
				if f.IsDir {
					return s.Of(s.Cursor(s.CursorPointer))
				}
				return s.Attr{}
			}))).OnClick(func() {
			if f.IsDir && !b.pickAny {
				b.load(f.Path)
			}
		}).OnPointer(func(e ui.PointerEvent) {
			if b.pickAny && f.IsDir && e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
				b.load(f.Path)
			}
		})
		row.Children(func() {
			if b.pickAny {
				remoteFileIcon(f)
			} else if f.IsDir {
				icon("folder-open", 15, colAccentHover)
			} else {
				icon("document", 15, colTextMuted)
			}
			ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(2))).Children(func() {
				ui.Text(f.Name).Style(s.Of(s.FontSize(13), s.TextColor(colText), s.SingleLine(true), s.Width(s.Fill)))
				meta := formatSize(f.Size)
				if f.IsDir {
					meta = "文件夹"
				}
				ui.Text(meta).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted)))
			})
			// 软链接弹窗中文件夹与文件都可作为指向目标；批量替换只允许选择文件。
			ui.Show(func() bool { return !f.IsDir || b.pickAny }, func() {
				if b.pickAny {
					ui.Show(picked, func() {
						drawerGlyph(iconCheckSVG, 16, colAccentHover)
					}, func() {
						listButton("选择", btnDefault, func() { b.pickFile(f) }).Style(s.MinHeight(26), s.FontSize(12), s.Padding(0, 10))
					})
					return
				}
				label := "选择"
				if picked() {
					label = "已选"
				}
				listButton(label, btnInfo, func() {
					if !b.isPicked(f.Path) {
						b.pickFile(f)
					}
				}).Style(s.Of(s.Padding(0, 8), s.MinHeight(24), s.FontSize(12), s.Radius(6), s.Shrink(0))).
					Disabled(picked)
			})
		})
		return
	}
	toggle := func() {
		next := map[string]bool{}
		for k, v := range b.checked.Peek() {
			next[k] = v
		}
		if next[f.Path] {
			delete(next, f.Path)
		} else {
			next[f.Path] = true
		}
		b.checked.Set(next)
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.MinHeight(38), s.Padding(8, 10), s.Gap(8), s.Align(s.Center),
		s.Radius(6), s.Cursor(s.CursorPointer), s.Background(s.Transparent))).OnClick(toggle).Children(func() {
		checkBoxBox(func() bool { return b.checked.Get()[f.Path] }, func() bool { return false })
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
		if f.IsDir {
			ui.Box().Style(s.Of(s.Height(22), s.Padding(0, 8), s.Radius(6), s.Align(s.Center), s.Justify(s.Center),
				s.Shrink(0), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
				s.Cursor(s.CursorPointer))).OnClick(func() { b.load(f.Path) }).Children(func() {
				ui.Text("进入").Style(s.Of(s.FontSize(11), s.TextColor(colAccentHover)))
			})
		}
	})
}

// browseEmpty 复刻 .file-migrate-empty。
func browseEmpty(text func() string) {
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(120), s.Align(s.Center), s.Justify(s.Center), s.Padding(24, 12))).
		Children(func() { ui.Text(text).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted), s.TextAlign(s.Center))) })
}

// migrateSkipped 无法纳入命令的条目（参考 buildLocalMigrateCommands 的 skipped）。
type migrateSkipped struct{ Path, Reason string }

// migrateCommand 本地迁移命令结果。
type migrateCommand struct {
	Command string
	Lines   []string
	Skipped []migrateSkipped
}

// buildLocalMigrateCommands 复刻 utils/migrateCommand.js 的 buildLocalMigrateCommands。
func buildLocalMigrateCommands(items []FileItem, destDir, mode string) (migrateCommand, error) {
	dest := normRemoteDir(destDir)
	if dest == "" || dest == "/" && strings.TrimSpace(destDir) == "" {
		return migrateCommand{}, fmt.Errorf("请选择目标目录")
	}
	if mode != "copy" && mode != "move" {
		return migrateCommand{}, fmt.Errorf("迁移方式无效")
	}
	list := make([]FileItem, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it.Path) != "" {
			list = append(list, it)
		}
	}
	if len(list) == 0 {
		return migrateCommand{}, fmt.Errorf("请至少选择一项")
	}
	destQuoted := shellQuotePath(dest)
	out := migrateCommand{}
	for _, it := range list {
		src := normRemoteDir(it.Path)
		if src == "" {
			continue
		}
		if isRemoteSubPath(src, dest) {
			out.Skipped = append(out.Skipped, migrateSkipped{src, "不能迁移到自身或其子目录内"})
			continue
		}
		destPath := joinRemotePath(dest, path.Base(src))
		if normRemoteDir(destPath) == src {
			out.Skipped = append(out.Skipped, migrateSkipped{src, "源与目标相同"})
			continue
		}
		srcQuoted, destPathQuoted := shellQuotePath(src), shellQuotePath(destPath)
		op := "mv -f " + srcQuoted + " " + destQuoted
		if mode == "copy" {
			if it.IsDir {
				op = "cp -rf " + srcQuoted + " " + destQuoted
			} else {
				op = "cp -f " + srcQuoted + " " + destQuoted
			}
		}
		out.Lines = append(out.Lines, "rm -rf "+destPathQuoted+" && "+op)
	}
	if len(out.Lines) == 0 {
		hint := "无法生成命令"
		if len(out.Skipped) > 0 {
			parts := make([]string, 0, len(out.Skipped))
			for _, v := range out.Skipped {
				parts = append(parts, v.Path+": "+v.Reason)
			}
			hint = strings.Join(parts, "；")
		}
		return migrateCommand{Skipped: out.Skipped}, fmt.Errorf("%s", hint)
	}
	out.Command = strings.Join(out.Lines, "\n")
	return out, nil
}

// sshTargetLabel 复刻 utils/scpCommand.js 的 sshTarget。
func sshTargetLabel(srv ServerItem) string {
	user := strings.TrimSpace(srv.Username)
	if user == "" {
		user = "root"
	}
	return user + "@" + strings.TrimSpace(srv.Host)
}

// sshPortArg 复刻 utils/scpCommand.js 的 sshPortArg（22 端口省略）。
func sshPortArg(port int) string {
	if port == 22 {
		return ""
	}
	return fmt.Sprintf(" -P %d", port)
}

// buildCrossServerScpCommand 复刻 buildCrossServerScpCommand：当前服务器 → 其他服务器。
func buildCrossServerScpCommand(target ServerItem, paths []string, destDir string) (string, error) {
	host := strings.TrimSpace(target.Host)
	if host == "" {
		return "", fmt.Errorf("目标服务器地址无效")
	}
	port := target.Port
	if port <= 0 {
		port = 22
	}
	list := trimNonEmpty(paths)
	if len(list) == 0 {
		return "", fmt.Errorf("请至少选择一项")
	}
	dest := strings.TrimSpace(destDir)
	if dest == "" {
		return "", fmt.Errorf("请选择目标目录")
	}
	quoted := make([]string, 0, len(list))
	for _, p := range list {
		quoted = append(quoted, shellQuotePath(p))
	}
	return fmt.Sprintf("scp -r -o StrictHostKeyChecking=no%s -- %s %s:%s",
		sshPortArg(port), strings.Join(quoted, " "), sshTargetLabel(target), shellQuotePath(dest)), nil
}

// buildCrossServerScpPullCommand 复刻 buildCrossServerScpPullCommand：其他服务器 → 当前服务器。
func buildCrossServerScpPullCommand(source ServerItem, paths []string, destDir string) (string, error) {
	host := strings.TrimSpace(source.Host)
	if host == "" {
		return "", fmt.Errorf("源服务器地址无效")
	}
	port := source.Port
	if port <= 0 {
		port = 22
	}
	list := trimNonEmpty(paths)
	if len(list) == 0 {
		return "", fmt.Errorf("请至少选择一项")
	}
	dest := strings.TrimSpace(destDir)
	if dest == "" {
		return "", fmt.Errorf("请选择目标目录")
	}
	remote := sshTargetLabel(source)
	quoted := make([]string, 0, len(list))
	for _, p := range list {
		quoted = append(quoted, remote+":"+shellQuotePath(p))
	}
	return fmt.Sprintf("mkdir -p %s && scp -r -o StrictHostKeyChecking=no%s -- %s %s",
		shellQuotePath(dest), sshPortArg(port), strings.Join(quoted, " "), shellQuotePath(dest)), nil
}

func trimNonEmpty(list []string) []string {
	out := make([]string, 0, len(list))
	for _, v := range list {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// runTerminalCommand 复刻 onQuickCommandRun：把命令送入终端并关闭当前工具窗口。
func (t *TerminalTab) runTerminalCommand(a *App, cmd string, refresh bool) {
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	if t.Status.Peek() != "connected" || t.SessionID == "" {
		toast("终端未连接")
		return
	}
	if err := t.rawSend(cmd + "\r"); err != nil {
		toastError(err)
		return
	}
	t.History = append(t.History, cmd)
	t.HistoryIdx = len(t.History)
	t.dialogOpen.Set("")
	if refresh {
		time.AfterFunc(1200*time.Millisecond, func() { a.schedule(func() { t.refreshFiles(a) }) })
	}
}
