package appui

import (
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

func mirrorDirty(text string, info terminal.DockerMirrorInfo) bool {
	return !slices.Equal(mirrorLines(text), info.RegistryMirrors)
}

func mirrorProblem(m terminal.DockerMirrorInfo) string {
	switch {
	case !m.DockerInstalled:
		return "未检测到 Docker，请检查安装状态和访问权限。"
	case m.ConfigExists && !m.ConfigReadable:
		return "无法读取配置文件，请检查访问权限。"
	case m.ConfigExists && !m.ConfigValid:
		return "daemon.json 格式无效，请修复后刷新。"
	}
	return ""
}
func mirrorListPicker(a *App, edit *ui.Signal[string]) {
	open := ui.NewSignal(true)
	modalDialog(open, "推荐镜像源", 560, func() {
		ui.Text("请确认来源可信后再添加。添加后仍需保存配置。").Style(subtleSt)
		for _, v := range recommendedMirrors {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10), s.Radius(8), s.Background(colSidebar), s.Gap(10), s.Align(s.Center))).Children(func() {
				icon("link", 16, colInfoText)
				ui.Column().Style(s.Of(s.Grow(1), s.Gap(4))).Children(func() { ui.Text(v.url).Style(labelSt); ui.Text(v.note).Style(subtleSt) })
				copyChip(a, v.url)
				ui.Dynamic(func() {
					if slices.Contains(mirrorLines(edit.Get()), v.url) {
						dlgTag("已添加", drawerGreen, colAccentSoft)
						return
					}
					actionButton("添加", btnSuccess, btnToolbar, func() { edit.Set(strings.Join(append(mirrorLines(edit.Peek()), v.url), "\n")) }).Disabled(func() bool { return len(mirrorLines(edit.Get())) >= 10 })
				})
			})
		}
	}, func() {
		dlgDefaultButton("复制全部", func() {
			var urls []string
			for _, v := range recommendedMirrors {
				urls = append(urls, v.url)
			}
			ui.Current().WriteClipboard(strings.Join(urls, "\n"))
			toast("已复制")
		})
		dlgPrimaryButton("完成", func() { open.Set(false) })
	})
}
func mirrorSettings(a *App, sid string, info *ui.Signal[terminal.DockerMirrorInfo], edit *ui.Signal[string], busy, loaded *ui.Signal[bool], status *ui.Signal[string], load func(), save func(bool)) {
	preview := ui.NewSignal(0)
	dirty := func() bool { return mirrorDirty(edit.Get(), info.Get()) }
	blocked := func() bool {
		return busy.Get() || !loaded.Get() || mirrorProblem(info.Get()) != "" || terminal.ValidateDockerMirrors(mirrorLines(edit.Get())) != nil
	}
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10), s.Align(s.Center), s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(9), s.Shrink(0))).Children(func() {
		icon("document", 18, colInfoText)
		ui.Dynamic(func() {
			m := info.Get()
			file := m.ConfigPath
			if file == "" {
				file = "/etc/docker/daemon.json"
			}
			ui.Text(file).Style(s.Of(s.Font("Consolas, monospace"), s.FontSize(14), s.SingleLine(true), s.MinWidth(0), s.TextColor(colText))).Tooltip(file)
			copyChip(a, file)
			if busy.Get() {
				ui.Spinner()
			}
			if status.Get() != "" {
				color := colDangerText
				if busy.Get() || sid == "" {
					color = colTextMuted
				}
				ui.Text(status.Get()).Style(s.Of(s.TextColor(color), s.FontSize(12), s.SingleLine(true), s.MinWidth(0))).Tooltip(status.Get())
			} else if problem := mirrorProblem(m); problem != "" {
				ui.Text(problem).Style(s.Of(s.SingleLine(true), s.TextColor(colDangerText), s.FontSize(12))).Tooltip(problem)
			} else if !m.ConfigExists {
				dlgTag("保存时创建", colInfoText, colInfoSoft)
			} else {
				dlgTag("配置正常", drawerGreen, colAccentSoft)
			}
		})
		ui.Spacer()
		dlgDefaultButton("刷新", load).Disabled(busy.Get)
	})
	ui.Dynamic(func() {
		if flags := info.Get().SystemdMirrors; len(flags) > 0 {
			ui.Text("systemd 参数可能覆盖文件配置    " + strings.Join(flags, "  ")).Style(s.Of(s.FontSize(12), s.TextColor(colWarningText), s.SingleLine(true))).Tooltip(strings.Join(flags, "\n"))
		}
	})
	body := ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)))
	size := body.Size()
	body.Children(func() {
		ui.DynamicOn(func() bool { w := size.Get().Width; return w > 0 && w < 810 }, func(narrow bool) {
			layout := ui.Row
			if narrow {
				layout = ui.Column
			}
			layout().Style(s.Of(s.Width(s.Fill), s.Dynamic(func() s.Attr {
				h := max(float32(285), size.Get().Height)
				if narrow {
					h = max(h, 546)
				}
				return s.Height(h)
			}), s.Gap(16), s.Align(s.Stretch))).Children(func() {
				common := s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.MinHeight(265), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(10), s.Padding(16), s.Gap(12))
				ui.Column().Style(common).Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
						icon("edit", 17, drawerGreen)
						ui.Text("镜像源设置").Style(h2St)
						ui.Dynamic(func() {
							if dirty() {
								dlgTag("未保存", colWarningText, colWarningSoft)
							}
						})
						ui.Spacer()
						actionButton("推荐镜像源", btnInfo, btnToolbar, func() { mirrorListPicker(a, edit) }).Disabled(busy.Get)
					})
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
						ui.Text("每行一个地址，按填写顺序保存").Style(subtleSt)
						ui.Spacer()
						ui.Text(func() string { return fmt.Sprintf("%d / 10", len(mirrorLines(edit.Get()))) }).Style(subtleSt)
					})
					ui.TextArea(edit).Placeholder("https://mirror.example.com").Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(80), s.Font("Consolas, monospace"), s.FontSize(14), s.TextColor(colText), s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(8), s.Padding(12))).Disabled(busy.Get)
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center))).Children(func() {
						ui.Dynamic(func() {
							urls := mirrorLines(edit.Get())
							hint := "保存后需重启 Docker 才能生效"
							color := colTextMuted
							if err := terminal.ValidateDockerMirrors(urls); err != nil {
								hint = err.Error()
								color = colDangerText
							} else if len(urls) == 0 && dirty() {
								hint = "将移除已保存的镜像源"
								color = colWarningText
							}
							ui.Text(hint).Style(s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(12), s.SingleLine(true), s.TextColor(color))).Tooltip(hint)
						})
						listButton("还原", btnDefault, func() { edit.Set(strings.Join(info.Peek().RegistryMirrors, "\n")) }).Disabled(func() bool { return busy.Get() || !dirty() })
					})
				})
				ui.Column().Style(s.Of(common, s.Background(colSidebar))).Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
						segmentedTabs(preview, []string{"当前生效源", "配置原文"})
						ui.Spacer()
						listButton("复制", btnDefault, func() {
							m := info.Peek()
							v := strings.Join(m.EffectiveMirrors, "\n")
							if preview.Peek() == 1 {
								v = m.RawConfig
							}
							ui.Current().WriteClipboard(v)
							toast("已复制")
						}).Disabled(func() bool {
							m := info.Get()
							if preview.Get() == 1 {
								return m.RawConfig == ""
							}
							return len(m.EffectiveMirrors) == 0
						})
					})
					ui.Dynamic(func() {
						m := info.Get()
						if preview.Get() == 1 {
							if m.RawConfig == "" {
								dlgEmpty("暂无可读取的配置文件")
								return
							}
							ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(colSurface), s.Radius(7), s.Padding(12))).Children(func() {
								ui.Text(m.RawConfig).Style(s.Of(s.Width(s.Fill), s.Font("Consolas, monospace"), s.FontSize(13), s.TextColor(colText)))
							})
							return
						}
						if !loaded.Get() {
							dlgEmpty("尚未读取到镜像源")
							return
						}
						if !m.DockerInstalled {
							dlgEmpty("Docker 不可用")
							return
						}
						ui.Textf("Docker 当前使用的镜像源  ·  %d 个", len(m.EffectiveMirrors)).Style(subtleSt)
						if len(m.EffectiveMirrors) == 0 {
							dlgEmpty("未检测到加速源，默认使用 Docker Hub")
						} else {
							ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
								ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
									for i, url := range m.EffectiveMirrors {
										ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Padding(10, 12), s.Gap(10), s.Background(colSurface), s.Radius(8), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
											dlgTag(fmt.Sprintf("%02d", i+1), drawerGreen, colAccentSoft)
											ui.Text(url).Style(s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.TextColor(colText))).Tooltip(url)
											copyChip(a, url)
										})
									}
								})
							})
						}
						if len(m.OtherKeys) > 0 {
							keys := strings.Join(m.OtherKeys, "、")
							ui.Text("保留其他配置项    " + keys).Style(s.Of(subtleSt, s.SingleLine(true))).Tooltip(keys)
						}
					})
				})
			})
		})
	})
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Wrap(true), s.Shrink(0))).Children(func() {
		actionButton("测试拉取", btnSuccess, btnRegular, func() { mirrorTest(a, sid, edit.Peek(), info.Peek().EffectiveMirrors) })
		ui.Spacer()
		dlgDefaultButton("仅保存配置", func() {
			if len(mirrorLines(edit.Peek())) == 0 {
				confirmDialog(ui.NewSignal(true), "移除镜像源", "确认从 daemon.json 中移除所有镜像源？", "确认移除", func() { save(false) })
				return
			}
			save(false)
		}).Disabled(func() bool { return blocked() || !dirty() })
		dlgPrimaryButton("保存并重启 Docker", func() {
			desc := "保存配置并重启 Docker 将暂时中断容器服务，是否继续？"
			if len(mirrorLines(edit.Peek())) == 0 {
				desc = "将移除全部镜像源并重启 Docker，容器服务会暂时中断。是否继续？"
			}
			confirmDialog(ui.NewSignal(true), "保存并重启 Docker", desc, "保存并重启", func() { save(true) })
		}).Disabled(blocked)
	})
}
