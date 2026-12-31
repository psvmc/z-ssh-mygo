package appui

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"os"
	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/models"
)

type updateResult = models.UpdateCheckResult

// registerSettingsDialogs 注册偏好设置、同步设置、关于与更新对话框。
func registerSettingsDialogs(a *App) {
	preferencesDialog(a, a.prefsModel)
	syncSettingsDialog(a, a.syncModel)
	aboutDialog(a)
	updateConfirmDialog(a)
	updateProgressDialog(a)
}

// formRow 参考 el-form-item：左侧标签 + 右侧内容。
func formRow(label string, content func()) {
	formRowWidth(label, 120, content)
}

func formRowWidth(label string, labelW float32, content func()) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Start))).Children(func() {
		ui.Text(label).Style(s.Of(s.Width(labelW), s.FontSize(13), s.TextColor(colText), s.Padding(6, 0, 0, 0)))
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(content)
	})
}

func formRowHint(label string, content func(), hint string) {
	formRow(label, func() {
		content()
		if hint != "" {
			ui.Text(hint).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.LineHeight(1.5)))
		}
	})
}

// prefsModel 偏好设置表单模型，在打开前填充。
type prefsModel struct {
	theme       *ui.Signal[int]
	editor      *ui.Signal[string]
	downloadDir *ui.Signal[string]
	showGroups  *ui.Signal[bool]
}

func newPrefsModel() *prefsModel {
	return &prefsModel{
		theme:       ui.NewSignal(0),
		editor:      ui.NewSignal(""),
		downloadDir: ui.NewSignal(""),
		showGroups:  ui.NewSignal(false),
	}
}

func (m *prefsModel) fill(a *App) {
	cur := a.Settings.Peek()
	if cur.AppTheme == "dark" {
		m.theme.Set(1)
	} else {
		m.theme.Set(0)
	}
	m.editor.Set(cur.DefaultEditor)
	m.downloadDir.Set(cur.DownloadDir)
	m.showGroups.Set(cur.ShowGroupServers)
}

// prefsCard 偏好设置分组卡片：标题 + 可选说明 + 内容。
func prefsCard(title, hint string, body func()) ui.Element {
	return ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6), s.Padding(8, 12), s.Radius(10),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(3))).Children(func() {
			ui.Text(title).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText)))
			if hint != "" {
				ui.Text(hint).Style(s.Of(s.FontSize(12), s.LineHeight(1.55), s.TextColor(colTextMuted)))
			}
		})
		body()
	})
}

// prefsHint 表单项下方说明文字。
func prefsHint(text string) {
	ui.Text(text).Style(s.Of(s.FontSize(12), s.LineHeight(1.55), s.TextColor(colTextMuted)))
}

// prefsInput 偏好设置输入框：与主题一致的圆角边框与聚焦环。
func prefsInput(value *ui.Signal[string], placeholder string) ui.Element {
	focus := ui.NewSignal(false)
	hover := ui.NewSignal(false)
	el := ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(36), s.Radius(8), s.Padding(0, 10),
		s.Background(colField), s.BorderWidth(1), s.Cursor(s.CursorText),
		s.Dynamic(func() s.Attr {
			switch {
			case focus.Get():
				return s.Of(s.BorderColor(colAccent), s.Background(colField))
			case hover.Get():
				return s.Of(s.BorderColor(colFieldBorder), s.Background(colFieldHover))
			}
			return s.Of(s.BorderColor(colFieldBorder), s.Background(colField))
		}))).OnHover(hover.Set).Children(func() {
		input := ui.TextInput(value).Placeholder(placeholder).
			Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(34), s.Padding(0), s.FontSize(13),
				s.BorderWidth(0), s.Radius(0), s.Background(s.Transparent), s.TextColor(colText)))
		input.OnFocus(focus.Set)
	})
	return el
}

// prefsThemeCard 主题选择卡片：每项带预览色块、名称与选中标记。
func prefsThemeCard(sel *ui.Signal[int], idx int, label, desc string, bg, panel, accent, fg s.Color) ui.Element {
	active := func() bool { return sel.Get() == idx }
	return ui.Row().Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(54), s.Padding(6, 10),
		s.Gap(10), s.Align(s.Center), s.Radius(10), s.Cursor(s.CursorPointer),
		s.BorderWidth(1), s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.Background(colAccentSoft), s.BorderColor(colAccent))
			}
			return s.Of(s.Background(colField), s.BorderColor(colBorder))
		}))).OnClick(func() { sel.Set(idx) }).Children(func() {
		// 缩略预览：模拟标题栏 + 面板 + 主色按钮
		ui.Column().Style(s.Of(s.Width(68), s.Height(42), s.Shrink(0), s.Radius(6), s.Overflow(s.Clip),
			s.Background(bg), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(13), s.Background(panel), s.Padding(0, 6),
				s.Align(s.Center), s.Gap(4))).Children(func() {
				ui.Box().Style(s.Of(s.Width(5), s.Height(5), s.Radius(999), s.Background(accent)))
				ui.Box().Style(s.Of(s.Width(22), s.Height(3), s.Radius(2), s.Background(fg)))
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Padding(6, 6), s.Gap(6), s.Align(s.Center))).Children(func() {
				ui.Box().Style(s.Of(s.Width(14), s.Height(14), s.Radius(4), s.Background(accent)))
				ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(3))).Children(func() {
					ui.Box().Style(s.Of(s.Width(s.Percent(78)), s.Height(3), s.Radius(2), s.Background(fg)))
					ui.Box().Style(s.Of(s.Width(s.Percent(52)), s.Height(3), s.Radius(2), s.Background(fg)))
				})
			})
		})
		ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
			ui.Text(label).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText)))
			ui.Text(desc).Style(s.Of(s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true))).Tooltip(desc)
		})
		// 选中标记
		ui.Box().Style(s.Of(s.Width(20), s.Height(20), s.Radius(999), s.Shrink(0), s.Align(s.Center),
			s.Justify(s.Center), s.BorderWidth(1), s.Dynamic(func() s.Attr {
				if active() {
					return s.Of(s.Background(colAccent), s.BorderColor(colAccent))
				}
				return s.Of(s.Background(colSurface), s.BorderColor(colBorder))
			}))).Children(func() {
			ui.Show(active, func() { icon("check", 12, colAccentWhite) })
		})
	})
}

// preferencesDialog 复刻 PreferencesDialog：外观、路径与行为、更新三组卡片。
func preferencesDialog(a *App, m *prefsModel) {
	theme, editor, downloadDir, showGroups := m.theme, m.editor, m.downloadDir, m.showGroups
	dialogWithClose(a.PrefsDialog, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(s.Percent(86)), s.MaxWidth(920), s.MaxHeight(s.Percent(92)), s.Padding(0), s.Gap(0),
			s.Radius(12), s.Overflow(s.Clip), s.Background(colBG), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
			s.Gap(10), s.Shrink(0), s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Box().Style(s.Of(s.Width(30), s.Height(30), s.Radius(8), s.Align(s.Center), s.Justify(s.Center),
				s.Background(colAccentSoft))).Children(func() { icon("setting", 16, colAccentHover) })
			ui.Column().Style(s.Of(s.Gap(1), s.MinWidth(0))).Children(func() {
				ui.Text("偏好设置").Style(s.Of(titleSt, s.NoWrap(true)))
				ui.Text("外观、路径与行为").Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.NoWrap(true)))
			})
		})
		ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(8, 14), s.Gap(6))).Children(func() {
				// 外观
				prefsCard("外观", "", func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Stretch))).Children(func() {
						prefsThemeCard(theme, 0, "亮色", "浅灰背景与白色面板，适合明亮环境",
							s.Hex("#eef1f6"), s.Hex("#ffffff"), s.Hex("#22c55e"), s.Hex("#1e293b"))
						prefsThemeCard(theme, 1, "暗色", "石板灰背景，搭配柔和青绿与灰白文字",
							nightBG, nightPanel, nightAccent, nightMuted)
					})
				})
				// 路径与行为
				prefsCard("路径与行为", "", func() {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
						ui.Text("文档打开程序").Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText)))
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
							prefsInput(editor, "留空则使用系统默认关联程序").Style(s.Grow(1))
							dlgDefaultButton("浏览", func() {
								go func() {
									p, err := pickExecutable()
									a.postError(err)
									if err == nil && p != "" {
										a.schedule(func() { editor.Set(p) })
									}
								}()
							})
						})
						prefsHint("远程文件双击编辑时将使用此程序打开本地临时副本；保存后自动上传。Windows 下 VS Code 请填写 Code.exe 完整路径，或安装 shell 命令后填写 code。")
					})
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(colBorder)))
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(6))).Children(func() {
						ui.Text("下载目录").Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText)))
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
							prefsInput(downloadDir, "留空则使用 用户/Downloads/Z_SSH_ROOT").Style(s.Grow(1))
							dlgDefaultButton("浏览", func() {
								go func() {
									p, err := pickDirectory()
									a.postError(err)
									if err == nil && p != "" {
										a.schedule(func() { downloadDir.Set(p) })
									}
								}()
							})
						})
						prefsHint("远程文件/文件夹下载保存位置；实际文件在「下载目录/年月日-时分秒/」下（如 2026-06-04-15-30-45）。")
					})
					ui.Box().Style(s.Of(s.Width(s.Fill), s.Height(1), s.Background(colBorder)))
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
							ui.Text("分组服务器").Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText)))
							prefsHint("开启后左侧分组树下显示各分组内的服务器，双击服务器可快速连接。")
						})
						ui.Switch(showGroups, "").Style(s.Shrink(0))
					})
				})
				prefsCard("配置备份", "编辑或删除服务器和分组、保存偏好设置、导入配置前自动备份。最近 10 份保存在本机，包含密码和私钥。", func() {
					dlgDefaultButton("打开备份目录", func() {
						go func() {
							dir := database.BackupDir()
							if err := os.MkdirAll(dir, 0700); err != nil {
								a.postError(err)
								return
							}
							a.postError(a.Client.Post("/api/system/open-path", map[string]string{"path": dir}, nil))
						}()
					})
				})
				// 软件更新
				prefsCard("软件更新", "启动后会自动检查 GitHub Release；生产构建支持一键下载替换并重启。", func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Justify(s.SpaceBetween))).Children(func() {
						ui.Row().Style(s.Of(s.Gap(8), s.Align(s.Center), s.MinWidth(0))).Children(func() {
							icon("info", 15, colInfoText)
							ui.Text("当前版本 v" + a.Version.Peek()).Style(s.Of(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText)))
						})
						dlgDefaultButton("检查更新", func() {
							a.PrefsDialog.Set(false)
							a.checkUpdate(true)
						})
					})
				})
			})
		})
		formFooter(func() {
			dlgDefaultButton("取消", func() { a.PrefsDialog.Set(false) })
			dlgPrimaryButton("保存设置", func() {
				next := a.Settings.Peek()
				if theme.Peek() == 1 {
					next.AppTheme = "dark"
				} else {
					next.AppTheme = "light"
				}
				next.DefaultEditor = editor.Peek()
				next.DownloadDir = downloadDir.Peek()
				next.ShowGroupServers = showGroups.Peek()
				go func() {
					err := a.saveSettings(next)
					a.postError(err)
					if err == nil {
						a.schedule(func() {
							a.PrefsDialog.Set(false)
							toast("设置已保存")
						})
					}
				}()
			})
		})
	})
}

// syncModel 同步设置表单模型。
type syncModel struct {
	repo   *ui.Signal[string]
	branch *ui.Signal[string]
	token  *ui.Signal[string]
}

func newSyncModel() *syncModel {
	return &syncModel{
		repo:   ui.NewSignal(""),
		branch: ui.NewSignal("main"),
		token:  ui.NewSignal(""),
	}
}

func (m *syncModel) fill(a *App) {
	cur := a.Settings.Peek()
	m.repo.Set(cur.GitRepo)
	m.branch.Set(cur.GitBranch)
	m.token.Set(cur.GitToken)
}

func syncProgressDialog(open *ui.Signal[bool]) {
	dialogWithClose(open, func(panel ui.Element) {
		panel.Style(s.Of(dialogSt, s.Width(380), s.MaxWidth(s.Percent(96)), s.Shadow(s.BoxShadow{Y: 10, Blur: 32, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Padding(22, 48, 22, 22))).Children(func() {
			ui.Box().Style(s.Of(s.Width(44), s.Height(44), s.Radius(14), s.Background(colAccentSoft), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
				ui.Spinner().Label("同步进度").Style(s.Of(s.Width(24), s.Height(24), s.TextColor(buttonColors[btnSuccess].text)))
			})
			ui.Column().Style(s.Of(s.Gap(6), s.MinWidth(0), s.Grow(1))).Children(func() {
				ui.Text("正在同步设置").Style(titleSt)
				ui.Text("关闭此窗口后，同步将在后台继续。").Style(subtleSt)
			})
		})
	})
}

// syncSettingsDialog 复刻 SyncSettingsDialog：520px 弹窗。
func syncSettingsDialog(a *App, m *syncModel) {
	repo, branch, token := m.repo, m.branch, m.token
	syncNow := func(action string) {
		next := a.Settings.Peek()
		next.GitRepo, next.GitBranch, next.GitToken = repo.Peek(), branch.Peek(), token.Peek()
		a.runSync(action, next, false)
	}
	syncProgressDialog(a.SyncBusy)
	dialogWithClose(a.SyncDialog, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(680), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(92)), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
			s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Text("同步设置").Style(titleSt)
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(16), s.Overflow(s.Scroll))).Children(func() {
			formRowWidth("Git 仓库", 100, func() {
				ui.TextInput(repo).Placeholder("https://github.com/user/repo.git").Style(inputSt)
			})
			formRowWidth("分支", 100, func() {
				ui.TextInput(branch).Placeholder("main").Style(inputSt)
			})
			formRowWidth("访问令牌", 100, func() {
				ui.TextInput(token).Password(true).Placeholder("Personal Access Token（可选）").Style(inputSt)
			})
			formRowWidth("Git 同步", 100, func() {
				ui.Row().Style(s.Of(s.Gap(12), s.Wrap(true))).Children(func() {
					dlgSuccessButton("推送到远程", func() {
						syncNow("push")
					})
					actionButton("从远程拉取", btnWarning, btnRegular, func() {
						syncNow("pull")
					})
				})
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(8, 12), s.Gap(8), s.Radius(6), s.Align(s.Start),
				s.Background(colInfoSoft), s.BorderWidth(1), s.BorderColor(colInfoBorder))).Children(func() {
				ui.Text("推送会将当前所有分组和服务器配置同步到 Git 仓库；拉取会用远程配置覆盖本地数据。").
					Style(s.Of(s.FontSize(12), s.TextColor(colInfoText), s.LineHeight(1.55)))
			})
		})
		formFooter(func() {
			dlgDefaultButton("取消", func() { a.SyncDialog.Set(false) })
			dlgPrimaryButton("保存设置", func() {
				next := a.Settings.Peek()
				next.GitRepo = repo.Peek()
				next.GitBranch = branch.Peek()
				next.GitToken = token.Peek()
				go func() {
					err := a.saveSettings(next)
					a.postError(err)
					if err == nil {
						a.schedule(func() {
							a.SyncDialog.Set(false)
							toast("同步设置已保存")
						})
					}
				}()
			})
		})
	})
}

// aboutDialog 复刻 AboutDialog：520px。
func aboutDialog(a *App) {
	dialogWithClose(a.AboutDialog, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(520), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(92)), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
			s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Text("应用简介").Style(titleSt)
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(6), s.Overflow(s.Scroll))).Children(func() {
			ui.Text("ZLink").Style(s.Of(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(colText)))
			ui.Text("版本 " + a.Version.Peek()).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
			ui.Text("跨平台 SSH / RDP 服务器连接与管理工具，便于集中维护主机、分组与日常运维操作。").
				Style(s.Of(s.FontSize(14), s.TextColor(colText), s.LineHeight(1.65), s.Padding(8, 0)))
			for _, item := range []string{
				"SSH、RDP 连接与多级分组管理",
				"内置终端、远程文件浏览（上传 / 下载 / 编辑 / 批量操作）",
				"服务器搜索、连接日志、状态监控",
				"导入 / 导出配置（JSON，含分组、服务器、常用指令）",
				"配置 Git 同步、偏好设置（主题、下载目录等）",
			} {
				ui.Text("• " + item).Style(s.Of(s.FontSize(14), s.TextColor(colText), s.LineHeight(1.65)))
			}
			divider()
			ui.Row().Style(s.Of(s.Gap(4))).Children(func() {
				ui.Text("作者：").Style(s.Of(s.FontSize(14), s.TextColor(colText)))
				ui.Text("码客说").Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colAccentHover)))
			})
			ui.Row().Style(s.Of(s.Gap(4))).Children(func() {
				ui.Text("网站：").Style(s.Of(s.FontSize(14), s.TextColor(colText)))
				ui.Text("https://www.psvmc.cn/").Style(s.Of(s.FontSize(14), s.TextColor(colAccentHover), s.Cursor(s.CursorPointer))).
					OnClick(func() {
						if c := ui.Current(); c != nil {
							c.OpenURL("https://www.psvmc.cn/")
						}
					})
			})
		})
	})
}

// updateModel 更新对话框模型，在打开前填充。
type updateModel struct {
	result   *ui.Signal[updateResult]
	checking *ui.Signal[bool]
	errored  *ui.Signal[string]

	// 更新进度弹窗状态：progress 由后端 /api/update/progress 轮询刷新，
	// updateOpen 控制进度弹窗显示，updateBusy 在下载安装期间阻止关闭。
	progress   *ui.Signal[models.UpdateDownloadProgress]
	updateOpen *ui.Signal[bool]
	updateBusy bool
}

func newUpdateModel() *updateModel {
	return &updateModel{
		result:     ui.NewSignal(updateResult{}),
		checking:   ui.NewSignal(false),
		errored:    ui.NewSignal(""),
		progress:   ui.NewSignal(models.UpdateDownloadProgress{}),
		updateOpen: ui.NewSignal(false),
	}
}

// updateConfirmDialog 复刻 UpdateConfirmDialog：680px。
func updateConfirmDialog(a *App) {
	m := a.updateModel
	dialogWithClose(a.UpdateDialog, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(680), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(92)), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
			s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Text("发现新版本").Style(titleSt)
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(10), s.Overflow(s.Scroll))).Children(func() {
			ui.Dynamic(func() {
				r := m.result.Get()
				var status string
				switch {
				case m.checking.Get():
					status = "正在检查更新…"
				case m.errored.Get() != "":
					status = "检查更新失败：" + m.errored.Get()
				case !r.Enabled:
					status = "当前构建未启用自动更新。"
				case r.Skipped:
					status = "已跳过版本 v" + r.LatestVersion + "，当前版本 v" + r.CurrentVersion
				case !r.Available:
					status = "当前已是最新版本 v" + r.CurrentVersion
				}
				if status != "" {
					ui.Text(status).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
					return
				}
				ui.Row().Style(s.Of(s.Gap(12), s.Align(s.Center))).Children(func() {
					ui.Text("版本").Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
					ui.Textf("v%s  →  v%s", r.CurrentVersion, r.LatestVersion).
						Style(s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText)))
				})
				if r.ReleaseName != "" {
					ui.Text(r.ReleaseName).Style(s.Of(s.FontSize(14), s.FontWeight(s.Medium), s.TextColor(colText)))
				}
				notes := r.Notes
				if notes == "" {
					notes = "暂无更新说明"
				}
				ui.Column().Style(s.Of(s.Width(s.Fill), s.MaxHeight(320), s.Padding(12, 14), s.Radius(8),
					s.Background(colCodeBG), s.BorderWidth(1), s.BorderColor(colBorder), s.Overflow(s.Scroll))).Children(func() {
					ui.Text(notes).Style(s.Of(s.FontSize(12), s.TextColor(colText), s.LineHeight(1.6)))
				})
				if r.ReleaseURL != "" {
					ui.Text("在 GitHub 查看 Release").Style(s.Of(s.FontSize(13), s.TextColor(colAccentHover), s.Cursor(s.CursorPointer))).
						OnClick(func() {
							if c := ui.Current(); c != nil {
								c.OpenURL(r.ReleaseURL)
							}
						})
				}
				moduleActions(func() {
					dlgDefaultButton("跳过该版本", func() {
						v := m.result.Peek().LatestVersion
						if v != "" {
							go func() {
								a.postError(a.Client.Post("/api/update/skip", map[string]string{"version": v}, nil))
							}()
						}
						a.UpdateDialog.Set(false)
					})
					ui.Row().Style(s.Of(s.Gap(10))).Children(func() {
						dlgDefaultButton("稍后", func() { a.UpdateDialog.Set(false) })
						dlgPrimaryButton("立即更新", func() {
							if !m.result.Peek().Available {
								return
							}
							a.UpdateDialog.Set(false)
							a.startUpdate()
						})
					})
				})
			})
		})
	})
}

// loadUpdateInfo 后台请求更新信息并写入模型。
func (a *App) loadUpdateInfo() {
	m := a.updateModel
	if m == nil {
		return
	}
	a.schedule(func() {
		m.result.Set(updateResult{})
		m.checking.Set(true)
		m.errored.Set("")
	})
	go func() {
		var resp struct {
			Success bool         `json:"success"`
			Data    updateResult `json:"data"`
		}
		err := a.Client.Get("/api/update/check", &resp)
		a.schedule(func() {
			m.checking.Set(false)
			if err != nil {
				m.errored.Set(err.Error())
				return
			}
			m.result.Set(resp.Data)
		})
	}()
}

// updateStageText 更新阶段文案。
func updateStageText(stage string) string {
	switch stage {
	case "downloading":
		return "正在下载更新包…"
	case "verifying":
		return "正在校验安装包…"
	case "launching":
		return "正在安装并准备重启…"
	default:
		return "准备下载…"
	}
}

// updatePercent 计算下载百分比；校验与安装阶段固定为 100。
func updatePercent(p models.UpdateDownloadProgress) int {
	if p.Stage == "verifying" || p.Stage == "launching" {
		return 100
	}
	if p.Total <= 0 {
		return 0
	}
	v := int((float64(p.Written)/float64(p.Total))*100 + 0.5)
	if v > 100 {
		v = 100
	}
	if v < 0 {
		v = 0
	}
	return v
}

// updateIndeterminate 下载阶段总大小未知时显示不确定进度动画。
func updateIndeterminate(p models.UpdateDownloadProgress) bool {
	return p.Stage == "downloading" && p.Total <= 0
}

// updateShowDetail 是否显示下载详情行。
func updateShowDetail(stage string) bool {
	return stage == "downloading" || stage == "verifying" || stage == "launching"
}

// formatUpdateBytes 字节数转为易读文本。
func formatUpdateBytes(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	}
	if n < 1024*1024*1024 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
	return fmt.Sprintf("%.2f GB", float64(n)/(1024*1024*1024))
}

// formatUpdateRate 下载速度文本，速度为 0 时不显示。
func formatUpdateRate(rate float64) string {
	if rate <= 0 {
		return ""
	}
	return formatUpdateBytes(int64(rate)) + "/s"
}

// updateDetailText 更新详情行文案。
func updateDetailText(p models.UpdateDownloadProgress) string {
	switch p.Stage {
	case "launching":
		return "下载完成，即将替换应用并重启"
	case "verifying":
		if p.Total > 0 {
			return formatUpdateBytes(p.Written) + " / " + formatUpdateBytes(p.Total)
		}
		return "校验中…"
	case "downloading":
		if p.Total > 0 {
			return formatUpdateBytes(p.Written) + " / " + formatUpdateBytes(p.Total)
		}
		if p.Written > 0 {
			return "已下载 " + formatUpdateBytes(p.Written)
		}
		return "连接服务器…"
	}
	return ""
}

// updateProgressDialog 复刻 UpdateProgressDialog：480px、无关闭按钮、不可关闭。
func updateProgressDialog(a *App) {
	m := a.updateModel
	if m == nil {
		return
	}
	ui.Watch(m.updateOpen.Get, func(open, _ bool) {
		if !open && m.updateBusy {
			m.updateOpen.Set(true)
		}
	})
	ui.Dialog(m.updateOpen, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(480), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 20, 16, 20), s.Align(s.Center),
			s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Text("正在更新").Style(titleSt)
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20, 20, 32, 20), s.Gap(0))).Children(func() {
			ui.Text(func() string {
				return updateStageText(m.progress.Get().Stage)
			}).Style(s.Of(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText)))
			ui.Box().Style(s.Width(s.Fill), s.Height(16))
			ui.ProgressBar(func() float64 {
				p := m.progress.Get()
				if updateIndeterminate(p) {
					return -1
				}
				return float64(updatePercent(p)) / 100
			}).Style(s.Of(s.Width(s.Fill), s.Height(10), s.Radius(5), s.Background(colBorder), s.TextColor(colAccent)))
			ui.Show(func() bool {
				return updateShowDetail(m.progress.Get().Stage)
			}, func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(12))
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12))).Children(func() {
					ui.Text(func() string {
						return updateDetailText(m.progress.Get())
					}).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
					ui.Text(func() string {
						p := m.progress.Get()
						if p.Stage != "downloading" {
							return ""
						}
						return formatUpdateRate(p.Rate)
					}).Style(s.Of(s.FontSize(13), s.TextColor(colInfoText), s.Shrink(0)))
				})
			})
		})
	})
}

// startUpdate 关闭确认弹窗并显示进度弹窗，后台下载安装包；完成后退出应用由更新助手完成安装与重启。
func (a *App) startUpdate() {
	m := a.updateModel
	if m == nil || m.updateBusy {
		return
	}
	m.updateBusy = true
	m.progress.Set(models.UpdateDownloadProgress{Stage: "preparing"})
	a.UpdateDialog.Set(false)
	m.updateOpen.Set(true)
	go func() {
		done := make(chan struct{})
		go func() {
			ticker := time.NewTicker(250 * time.Millisecond)
			defer ticker.Stop()
			poll := func() {
				var resp struct {
					Data models.UpdateDownloadProgress `json:"data"`
				}
				if err := a.Client.Get("/api/update/progress", &resp); err != nil {
					return
				}
				a.schedule(func() { m.progress.Set(resp.Data) })
			}
			poll()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					poll()
				}
			}
		}()
		err := a.Client.Post("/api/update/apply", nil, nil)
		close(done)
		if err != nil {
			a.schedule(func() {
				m.updateBusy = false
				m.updateOpen.Set(false)
				m.progress.Set(models.UpdateDownloadProgress{})
				toastError(err)
			})
			return
		}
		a.schedule(func() {
			p := m.progress.Peek()
			p.Active = true
			p.Stage = "launching"
			p.Written = p.Total
			m.progress.Set(p)
		})
		time.Sleep(700 * time.Millisecond)
		a.schedule(func() { mygo.App.Quit() })
		// 兜底：若主线程迟迟未处理退出，再请求一次；进程未退出则继续等待助手。
		time.Sleep(3 * time.Second)
		mygo.App.Quit()
	}()
}
