package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type updateResult struct {
	Available      bool   `json:"available"`
	Enabled        bool   `json:"enabled"`
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion"`
	ReleaseName    string `json:"releaseName"`
	Notes          string `json:"notes"`
	ReleaseURL     string `json:"releaseURL"`
}

// registerSettingsDialogs 注册偏好设置、同步设置、关于与更新对话框。
func registerSettingsDialogs(a *App) {
	preferencesDialog(a, a.prefsModel)
	syncSettingsDialog(a, a.syncModel)
	aboutDialog(a)
	updateConfirmDialog(a)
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

// preferencesDialog 复刻 PreferencesDialog：80% 宽紧凑弹窗、label-width 120。
func preferencesDialog(a *App, m *prefsModel) {
	theme, editor, downloadDir, showGroups := m.theme, m.editor, m.downloadDir, m.showGroups
	ui.Dialog(a.PrefsDialog, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(s.Percent(80)), s.MaxWidth(920), s.Padding(0), s.Gap(0), s.Radius(12),
			s.Overflow(s.Clip), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
			s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Text("偏好设置").Style(titleSt)
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(18), s.Overflow(s.Scroll))).Children(func() {
			formRow("应用主题", func() {
				ui.Row().Style(s.Of(s.Gap(2), s.Padding(3), s.Radius(10), s.BorderWidth(1), s.BorderColor(colBorder),
					s.Background(colMuted))).Children(func() {
					for i, lbl := range []string{"亮色", "暗色"} {
						i, lbl := i, lbl
						active := func() bool { return theme.Get() == i }
						ui.Box().Style(s.Of(s.MinHeight(28), s.Padding(0, 14), s.Radius(7), s.Align(s.Center),
							s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
								if active() {
									return s.Of(s.Background(colAccent), s.TextColor(colAccentWhite))
								}
								return s.Of(s.Background(s.Transparent), s.TextColor(colTextMuted))
							}))).OnClick(func() { theme.Set(i) }).Children(func() {
							ui.Text(lbl).Style(s.Of(s.FontSize(13), s.Dynamic(func() s.Attr {
								if active() {
									return s.Of(s.FontWeight(s.Medium), s.TextColor(colAccentWhite))
								}
								return s.TextColor(colTextMuted)
							})))
						})
					}
				})
			})
			formRowHint("文档打开程序", func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
					ui.TextInput(editor).Placeholder("留空则使用系统默认关联程序").Style(s.Grow(1))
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
			}, "远程文件双击编辑时将使用此程序打开本地临时副本；保存后自动上传。Windows 下 VS Code 请填写 Code.exe 完整路径，或安装 shell 命令后填写 code。")
			formRowHint("下载目录", func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
					ui.TextInput(downloadDir).Placeholder("留空则使用 用户/Downloads/Z_SSH_ROOT").Style(s.Grow(1))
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
			}, "远程文件/文件夹下载保存位置；实际文件在「下载目录/年月日-时分秒/」下（如 2026-06-04-15-30-45）。")
			formRowHint("分组服务器", func() {
				ui.Switch(showGroups, "")
			}, "开启后左侧分组树下显示各分组内的服务器，双击服务器可快速连接。")
			formRowHint("软件更新", func() {
				ui.Row().Style(s.Of(s.Gap(12), s.Align(s.Center))).Children(func() {
					ui.Text("当前版本 v" + a.Version.Peek()).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
					dlgDefaultButton("检查更新", func() {
						a.PrefsDialog.Set(false)
						a.checkUpdate(true)
					})
				})
			}, "启动后会自动检查 GitHub Release；生产构建支持一键下载替换并重启。")
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Align(s.Center), s.Justify(s.End),
			s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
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

// syncSettingsDialog 复刻 SyncSettingsDialog：520px 弹窗。
func syncSettingsDialog(a *App, m *syncModel) {
	repo, branch, token := m.repo, m.branch, m.token
	syncNow := func(action string) {
		next := a.Settings.Peek()
		next.GitRepo, next.GitBranch, next.GitToken = repo.Peek(), branch.Peek(), token.Peek()
		a.runSync(action, next, false)
	}
	ui.Dialog(a.SyncBusy, func(panel ui.Element) {
		panel.Style(s.Of(s.Padding(24), s.Radius(12), s.Background(colSurface)))
		ui.Text("正在同步 Git 配置…").Style(titleSt)
	})
	ui.Dialog(a.SyncDialog, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(520), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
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
					ui.Button("从远程拉取").Style(s.Of(s.Height(32), s.Padding(0, 14), s.FontSize(13), s.Radius(7),
						s.Background(colWarningText), s.TextColor(colAccentWhite), s.Cursor(s.CursorPointer))).OnClick(func() {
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
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Align(s.Center), s.Justify(s.End),
			s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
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
	ui.Dialog(a.AboutDialog, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(520), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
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
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Align(s.Center), s.Justify(s.End),
			s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
			dlgPrimaryButton("关闭", func() { a.AboutDialog.Set(false) })
		})
	})
}

// updateModel 更新对话框模型，在打开前填充。
type updateModel struct {
	result   *ui.Signal[updateResult]
	checking *ui.Signal[bool]
	errored  *ui.Signal[string]
}

func newUpdateModel() *updateModel {
	return &updateModel{
		result:   ui.NewSignal(updateResult{}),
		checking: ui.NewSignal(false),
		errored:  ui.NewSignal(""),
	}
}

// updateConfirmDialog 复刻 UpdateConfirmDialog：680px。
func updateConfirmDialog(a *App) {
	m := a.updateModel
	ui.Dialog(a.UpdateDialog, func(panel ui.Element) {
		panel.Style(s.Of(s.Width(680), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Align(s.Center),
			s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Text("发现新版本").Style(titleSt)
		})
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(20), s.Gap(10), s.Overflow(s.Scroll))).Children(func() {
			ui.Show(func() bool { return m.checking.Get() || m.errored.Get() != "" || !m.result.Get().Available }, func() {
				ui.Text(func() string {
					if m.checking.Get() {
						return "正在检查更新…"
					}
					if e := m.errored.Get(); e != "" {
						return "检查更新失败：" + e
					}
					r := m.result.Get()
					if !r.Enabled {
						return "当前构建未启用自动更新。"
					}
					if !r.Available {
						return "当前已是最新版本 v" + r.CurrentVersion
					}
					return ""
				}).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
			})
			ui.Show(func() bool { return m.result.Get().Available }, func() {
				ui.Dynamic(func() {
					r := m.result.Get()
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
				})
			})
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Align(s.Center), s.Justify(s.SpaceBetween),
			s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))).Children(func() {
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
					go func() {
						if err := a.Client.Post("/api/update/apply", nil, nil); err != nil {
							a.postError(err)
							return
						}
						a.schedule(func() { a.UpdateDialog.Set(false) })
					}()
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
