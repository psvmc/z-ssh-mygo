package appui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

type pullRow struct {
	source, state, message, duration string
}
type pullReport struct {
	image        string
	rows         []pullRow
	done, passed int
}

func newPullReport(image string, sources []string) pullReport {
	r := pullReport{image: image}
	for _, src := range sources {
		r.rows = append(r.rows, pullRow{source: src, state: "待测试"})
	}
	return r
}
func (r *pullReport) record(result terminal.DockerPullTestResult, err error) {
	row := &r.rows[r.done]
	row.state = "失败"
	if err != nil {
		row.message = err.Error()
	} else {
		row.message = result.Message
		row.duration = fmt.Sprintf("%d ms", result.DurationMS)
		if result.DurationMS >= 1000 {
			row.duration = fmt.Sprintf("%.2f s", float64(result.DurationMS)/1000)
		}
		if result.OK {
			row.state = "成功"
			r.passed++
		}
	}
	r.done++
}
func (r pullReport) text() string {
	var b strings.Builder
	fmt.Fprintf(&b, "测试镜像\t%s\n镜像源\t状态\t耗时\t说明", r.image)
	for _, row := range r.rows {
		fmt.Fprintf(&b, "\n%s\t%s\t%s\t%s", row.source, row.state, row.duration, strings.Join(strings.Fields(row.message), " "))
	}
	return b.String()
}

type pullRequest func(image, mirror string) (terminal.DockerPullTestResult, error)

func mirrorTest(a *App, sid, edited string, effective []string) {
	showPullTest(a, edited, effective, func(image, mirror string) (terminal.DockerPullTestResult, error) {
		url := "/api/ssh/docker/mirrors/test"
		if mirror != "" {
			url = "/api/ssh/docker/mirrors/check"
		}
		var resp struct{ Result terminal.DockerPullTestResult }
		err := a.Client.Post(url, map[string]string{"session_id": sid, "image": image, "mirror": mirror}, &resp)
		return resp.Result, err
	})
}

func showPullTest(a *App, edited string, effective []string, request pullRequest) {
	open, mode := ui.NewSignal(true), ui.NewSignal(0)
	images := [2]*ui.Signal[string]{ui.NewSignal("hello-world:latest"), ui.NewSignal("hello-world:latest")}
	reports := [2]*ui.Signal[pullReport]{ui.NewSignalFunc(pullReport{}, nil), ui.NewSignalFunc(pullReport{}, nil)}
	list := ui.NewSignal(edited)
	running := ui.NewSignal(-1)
	stopping := ui.NewSignal(false)
	disposed := false
	start := func() {
		idx := mode.Peek()
		name := strings.TrimSpace(images[idx].Peek())
		if running.Peek() != -1 || name == "" {
			return
		}
		sources := []string{"当前 Docker 配置"}
		if idx == 1 {
			sources = mirrorLines(list.Peek())
		}
		if len(sources) == 0 {
			return
		}
		running.Set(idx)
		stopping.Set(false)
		report := newPullReport(name, sources)
		var next func()
		next = func() {
			if disposed || !open.Peek() {
				return
			}
			if report.done == len(sources) || stopping.Peek() {
				for i := report.done; i < len(sources); i++ {
					report.rows[i].state = "已跳过"
				}
				reports[idx].Set(report)
				running.Set(-1)
				stopping.Set(false)
				return
			}
			report.rows[report.done].state = "测试中"
			reports[idx].Set(report)
			addr := ""
			if idx == 1 {
				addr = sources[report.done]
			}
			go func() {
				result, err := request(name, addr)
				a.schedule(func() {
					if disposed || !open.Peek() {
						return
					}
					report.record(result, err)
					next()
				})
			}()
		}
		next()
	}
	dialogWithClose(open, func(panel ui.Element) {
		ui.OnCleanup(func() { disposed = true })
		panel.Style(s.Of(s.Width(1020), s.MaxWidth(s.Percent(96)), s.Height(588), s.MaxHeight(s.Percent(92)), s.Padding(0), s.Gap(0), s.Background(colSurface), s.Radius(12), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(colBorder), s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG})))
		size := panel.Size()
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(60), s.Shrink(0), s.Padding(0, 48, 0, 20), s.Align(s.Center), s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
			ui.Dynamic(func() {
				if w := size.Get().Width; w > 0 && w < 490 {
					segmentedTabs(mode, []string{"测试镜像拉取", "逐个测试镜像源"})
					return
				}
				centeredDialogTabs("测试拉取", mode, []string{"测试镜像拉取", "逐个测试镜像源"})
			})
		})
		ui.DynamicOn(mode.Get, func(idx int) {
			batch := idx == 1
			image := images[idx]
			disabled := func() bool { return running.Get() == idx }
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(18, 20), s.Gap(14), s.Dynamic(func() s.Attr {
				if size.Get().Width < 790 || size.Get().Height < 480 {
					return s.Overflow(s.Scroll)
				}
				return s.Overflow(s.Clip)
			}))).Children(func() {
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(12), s.Align(s.Center), s.Shrink(0))).Children(func() {
					ui.Text("测试镜像").Style(labelSt)
					ui.TextInput(image).Placeholder("例如 hello-world:latest").OnSubmit(start).Style(s.Of(s.Grow(1), s.MinWidth(0), s.Height(36), s.Padding(0, 12), s.Font("Consolas, monospace"), s.Background(colSidebar), s.TextColor(colText), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(8))).Disabled(disabled)
					ui.Dynamic(func() {
						if running.Get() == idx {
							if batch {
								label := "停止"
								if stopping.Get() {
									label = "正在停止…"
								}
								dlgDangerButton(label, func() { stopping.Set(true) }).Disabled(stopping.Get)
							} else {
								ui.Spinner()
								ui.Text("拉取中…").Style(subtleSt)
							}
							return
						}
						label := "开始测试"
						if batch {
							label = "逐个测试"
						}
						dlgPrimaryButton(label, start).Disabled(func() bool {
							return running.Get() != -1 || strings.TrimSpace(image.Get()) == "" || batch && len(mirrorLines(list.Get())) == 0
						})
					})
				})
				ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8), s.Shrink(0))).Children(func() {
					icon("info", 15, colInfoText)
					ui.Text(func() string {
						if running.Get() != -1 && running.Get() != idx {
							return "另一模式正在测试，完成后可开始新测试。"
						}
						if batch && stopping.Get() {
							return "正在等待当前拉取结束，剩余镜像源将跳过。"
						}
						if batch {
							return "按列表顺序在远程主机拉取，成功后尝试删除测试镜像。不会更改 Docker 配置。"
						}
						return "使用远程主机当前生效的 Docker 配置拉取，成功后尝试删除测试镜像。"
					}).Style(s.Of(subtleSt, s.Grow(1), s.MinWidth(0)))
				})
				ui.Dynamic(func() {
					narrow := size.Get().Width > 0 && size.Get().Width < 790
					layout := ui.Row
					if narrow {
						layout = ui.Column
					}
					layout().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(305), s.Gap(14), s.Align(s.Stretch))).Children(func() {
						left := s.Width(325)
						if narrow {
							left = s.Height(162)
						}
						ui.Column().Style(s.Of(left, s.Shrink(0), s.Radius(10), s.Padding(14), s.Gap(10), s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder))).Children(func() {
							if batch {
								ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(7))).Children(func() {
									ui.Text("镜像源列表").Style(h2St)
									ui.Spacer()
									ui.Text(func() string { return fmt.Sprintf("%d 个地址", len(mirrorLines(list.Get()))) }).Style(subtleSt)
								})
								ui.TextArea(list).Placeholder("每行一个镜像源地址").Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(48), s.Font("Consolas, monospace"), s.FontSize(13), s.TextColor(colText), s.Background(colSurface), s.Padding(10), s.Radius(7), s.BorderWidth(1), s.BorderColor(colBorder))).Disabled(disabled)
								ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
									toolButton("取当前编辑源", func() { list.Set(edited) }).Disabled(disabled)
									toolButton("填入推荐源", func() {
										var urls []string
										for _, v := range recommendedMirrors {
											urls = append(urls, v.url)
										}
										list.Set(strings.Join(urls, "\n"))
									}).Disabled(disabled)
								})
								if !narrow {
									ui.Text("每行一个地址，重复地址只测试一次。").Style(subtleSt)
								}
							} else {
								ui.Text("当前生效源").Style(h2St)
								ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
									ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8))).Children(func() {
										if len(effective) == 0 {
											ui.Text("未配置镜像源，直连 Docker Hub").Style(subtleSt)
										}
										for i, addr := range effective {
											ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Background(colSurface), s.Radius(7), s.Padding(10))).Children(func() {
												ui.Textf("%02d", i+1).Style(subtleSt)
												ui.Text(addr).Style(s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.TextColor(colText))).Tooltip(addr)
												copyChip(a, addr)
											})
										}
									})
								})
								if !narrow {
									ui.Text("如需比较不同镜像源，请切换到「逐个测试镜像源」。").Style(subtleSt)
								}
							}
						})
						ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.MinHeight(235), s.BorderWidth(1), s.BorderColor(colBorder), s.Radius(10), s.Overflow(s.Clip))).Children(func() {
							ui.Dynamic(func() {
								report := reports[idx].Get()
								pullResults(report, batch, running.Get() == idx)
							})
						})
					})
				})
			})
		})
	})
}

func pullResults(r pullReport, batch, busy bool) {
	total := len(r.rows)
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(48), s.Shrink(0), s.Align(s.Center), s.Padding(0, 14), s.Gap(10), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
		ui.Text("测试结果").Style(h2St)
		if total != 0 {
			ui.Text(r.image).Style(s.Of(subtleSt, s.SingleLine(true), s.Grow(1), s.MinWidth(0))).Tooltip(r.image)
			toolButton("复制结果", func() { ui.Current().WriteClipboard(r.text()); toast("已复制测试结果") })
		}
	})
	if total == 0 {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10))).Children(func() {
			ui.Box().Style(s.Of(s.Width(52), s.Height(52), s.Radius(16), s.Align(s.Center), s.Justify(s.Center), s.Background(colInfoSoft))).Children(func() { icon("download", 25, colInfoText) })
			ui.Text("尚未开始测试").Style(h2St)
			hint := "开始测试后，这里会显示拉取状态和耗时。"
			if batch {
				hint = "逐个测试后，可对比各镜像源的耗时和失败原因。"
			}
			ui.Text(hint).Style(subtleSt)
		})
		return
	}
	if batch {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Gap(10))).Children(func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(8))).Children(func() {
				ui.Textf("进度 %d / %d", r.done, total).Style(labelSt)
				ui.Spacer()
				dlgTag(fmt.Sprintf("成功 %d", r.passed), drawerGreen, colAccentSoft)
				dlgTag(fmt.Sprintf("失败 %d", r.done-r.passed), colDangerText, colDangerSoft)
				if !busy && total > r.done {
					dlgTag(fmt.Sprintf("跳过 %d", total-r.done), colTextMuted, colMuted)
				}
			})
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(5), s.Background(colMuted), s.Radius(3), s.Overflow(s.Clip))).Children(func() {
				for i, n := range []int{r.passed, r.done - r.passed} {
					if n > 0 {
						ui.Box().Style(s.Of(s.Height(s.Fill), s.Width(s.Percent(100*float32(n)/float32(total))), s.Background([]s.Color{colAccent, colDangerText}[i])))
					}
				}
			})
		})
	}
	ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill))).Children(func() {
			for _, row := range r.rows {
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Gap(8), s.Padding(14), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))).Children(func() {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(10))).Children(func() {
						fg, bg := colTextMuted, colMuted
						switch row.state {
						case "测试中":
							fg, bg = colInfoText, colInfoSoft
							ui.Spinner()
						case "成功":
							fg, bg = drawerGreen, colAccentSoft
						case "失败":
							fg, bg = colDangerText, colDangerSoft
						}
						dlgTag(row.state, fg, bg)
						ui.Text(row.source).Style(s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(colText), s.SingleLine(true))).Tooltip(row.source)
						if row.duration != "" {
							ui.Text(row.duration).Style(labelSt)
						}
					})
					if row.message != "" {
						ui.Text(row.message).Style(s.Of(s.Width(s.Fill), s.FontSize(12), s.TextColor(colTextMuted))).Tooltip(row.message)
					}
				})
			}
		})
	})
}
