package appui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func symlinkSection(step, title string) {
	ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Box().Style(s.Width(22), s.Height(22), s.Radius(7), s.Background(colAccentSoft), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Text(step).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colAccentHover))
		})
		ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText))
	})
}

func symlinkDialog(app *App, t *TerminalTab, panel ui.Element) {
	b := newRemoteBrowser(app, ui.NewSignal(t.SessionID), "浏览远程文件", false, false)
	dir := normRemoteDir(t.Path.Peek())
	symlinkForm(app, t, panel, b, dir)
	openLoad(func() { b.load(dir) })
}

func symlinkForm(app *App, t *TerminalTab, panel ui.Element, b *remoteBrowser, dir string) {
	sid := t.SessionID
	name := ui.NewSignal("current")
	selected := ui.NewSignal(FileItem{})
	busy := ui.NewSignal(false)
	b.noSession = "请先连接服务器"
	b.pickAny = true
	b.pickFile = func(f FileItem) { selected.Set(f) }
	b.isPicked = func(p string) bool { return selected.Get().Path == p }
	targetPath := func() string {
		f := selected.Get()
		if f.Resolve != "" {
			return f.Resolve
		}
		return f.Path
	}
	preview := func() string { return joinRemotePath(dir, name.Get()) }
	problem := func() string {
		n := strings.TrimSpace(name.Get())
		if n == "" {
			return "请输入软连接名称"
		}
		if n == "." || n == ".." || strings.ContainsAny(n, "/\x00") {
			return "请输入有效名称，不能使用 /、. 或 .."
		}
		if preview() == targetPath() {
			return "软连接不能指向自身"
		}
		return ""
	}
	size := panel.Size()
	compact := func(attrs ...s.Attr) s.Attr {
		return s.Dynamic(func() s.Attr {
			if h := size.Get().Height; h > 0 && h < 490 {
				return s.Of(attrs...)
			}
			return s.Attr{}
		})
	}
	panel.Style(toolDialogPanelStyle(), s.MaxWidth(1020), s.MaxHeight(594))
	ui.Row().Style(s.Width(s.Fill), s.Height(64), compact(s.Height(50)), s.Padding(0, 20), s.Gap(12), s.Align(s.Center), s.Shrink(0), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder)).Children(func() {
		ui.Box().Style(s.Width(36), s.Height(36), s.Radius(10), s.Background(colAccentSoft), s.Align(s.Center), s.Justify(s.Center)).Children(func() { drawerGlyph(iconLinkSVG, 20, colAccentHover) })
		ui.Text("添加软连接").Style(titleSt)
	})
	ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16), s.Gap(14), compact(s.Padding(9), s.Gap(9)), s.Background(colSidebar), s.Align(s.Stretch)).Children(func() {
		b.view()
		ui.Column().Style(s.Width(s.Percent(44)), s.MinWidth(246), s.Shrink(0), s.MinHeight(0), s.Padding(16), s.Gap(14), compact(s.Padding(10), s.Gap(7)), s.Radius(10), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Scroll)).Children(func() {
			symlinkSection("2", "创建软连接")
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text("创建位置").Style(labelSt)
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					drawerGlyph(iconFolderOpenSVG, 16, colTextMuted)
					ui.Text(dir).Style(monoSt, s.FontSize(13), s.TextColor(colText), s.SingleLine(true), s.MinWidth(0), s.Grow(1)).Tooltip(dir)
				})
			})
			ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
				ui.Text("软连接名称").Style(labelSt)
				ui.TextInput(name).Placeholder("请输入软连接名称").MaxLength(80).Label("输入软连接名称").Style(inputSt, s.Height(36), s.FontSize(13), s.Radius(7)).Disabled(busy.Get)
				ui.Show(func() bool { return problem() != "" }, func() { ui.Text(problem).Style(s.FontSize(12), s.TextColor(colDangerText)) })
			})
			ui.Column().Style(s.Width(s.Fill), s.Padding(14), s.Gap(9), compact(s.Padding(8), s.Gap(4)), s.Background(colSidebar), s.Radius(9), s.BorderWidth(1), s.BorderColor(colBorder)).Children(func() {
				ui.Text("创建结果").Style(s.FontSize(12), s.TextColor(colTextMuted))
				pathStyle := s.Of(monoSt, s.FontSize(13), s.Width(s.Fill), s.SingleLine(true), s.TextColor(colText))
				ui.Text(func() string {
					if problem() != "" {
						return "—"
					}
					return preview()
				}).Style(pathStyle).Tooltip(preview)
				ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
					drawerGlyph(iconLinkSVG, 14, colAccentHover)
					ui.Text("指向路径").Style(s.FontSize(12), s.TextColor(colTextMuted))
				})
				ui.Show(func() bool { return targetPath() != "" }, func() {
					ui.Text(targetPath).Style(pathStyle, s.TextColor(colAccentHover)).Tooltip(targetPath)
				}, func() { ui.Text("请在左侧选择文件或文件夹").Style(subtleSt, s.FontSize(13)) })
			})
		})
	})
	ui.Row().Style(s.Width(s.Fill), s.Padding(12, 18), compact(s.Padding(8, 16)), s.Gap(10), s.Align(s.Center), s.Shrink(0), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder)).Children(func() {
		drawerGlyph(iconWarningSVG, 15, colWarningText)
		ui.Text("同名软连接将被替换").Style(s.FontSize(12), s.TextColor(colTextMuted))
		ui.Spacer()
		dlgDefaultButton("取消", func() { t.dialogOpen.Set("") }).Disabled(busy.Get)
		dlgPrimaryButton("创建", func() {
			target := targetPath()
			linkName := strings.TrimSpace(name.Peek())
			busy.Set(true)
			go func() {
				var resp struct {
					Message string `json:"message"`
				}
				err := app.Client.Post("/api/ssh/symlink", map[string]any{
					"session_id": sid, "remote_dir": dir, "name": linkName, "target": target,
				}, &resp)
				app.schedule(func() {
					busy.Set(false)
					if err != nil {
						toastError(err)
						return
					}
					msg := resp.Message
					if msg == "" {
						msg = "软连接创建成功"
					}
					toast(msg)
					t.refreshFiles(app)
					if t.dialogOpen.Peek() == "file-symlink" {
						t.dialogOpen.Set("")
					}
				})
			}()
		}).Disabled(func() bool { return busy.Get() || targetPath() == "" || problem() != "" })
	})
}
