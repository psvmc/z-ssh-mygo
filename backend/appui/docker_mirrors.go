package appui

import (
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"strings"
	"z-ssh-mygo/backend/internal/api"
	"z-ssh-mygo/backend/internal/terminal"
)

var recommendedMirrors = []struct{ url, note string }{
	{"https://docker.m.daocloud.io", "DaoCloud 镜像加速"},
	{"https://docker.1ms.run/", "毫秒镜像加速"},
	{"https://dockerproxy.net", "镜像代理加速"},
	{"https://docker.xuanyuan.me", "轩辕镜像加速"},
}

func mirrorLines(text string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, line := range strings.FieldsFunc(text, func(c rune) bool { return c == '\n' || c == '\r' || c == ',' }) {
		line = strings.TrimSpace(line)
		if line != "" && !seen[line] {
			seen[line] = true
			out = append(out, line)
		}
	}
	return out
}
func showMirrorList() {
	open := ui.NewSignal(true)
	var urls []string
	for _, v := range recommendedMirrors {
		urls = append(urls, v.url)
	}
	modalDialog(open, "推荐镜像源", 540, func() {
		for _, v := range recommendedMirrors {
			ui.Text(v.url + "    " + v.note).Style(labelSt)
		}
		ui.Text("请确认来源可信后再将地址粘贴到镜像源设置。").Style(subtleSt)
	}, func() {
		dlgDefaultButton("关闭", func() { open.Set(false) })
		dlgPrimaryButton("复制全部", func() { ui.Current().WriteClipboard(strings.Join(urls, "\n")); toast("已复制") })
	})
}

func sudoRetry(a *App, sid string, err error, retry func()) {
	var sudo *api.SudoError
	if !errors.As(err, &sudo) {
		toastError(err)
		return
	}
	open, pwd := ui.NewSignal(true), ui.NewSignal("")
	modalDialog(open, "需要 root 权限", 420, func() {
		ui.TextInput(pwd).Password(true).Placeholder("当前用户的 sudo 密码").Style(inputSt)
	}, func() {
		dlgDefaultButton("取消", func() { pwd.Set(""); open.Set(false) })
		dlgPrimaryButton("确定", func() {
			pass := pwd.Peek()
			pwd.Set("")
			go func() {
				e := a.Client.Post(withQuery("/api/ssh/sudo-password", map[string]string{"session_id": sid}), map[string]string{"password": pass}, nil)
				a.schedule(func() {
					if e != nil {
						toastError(e)
						return
					}
					if open.Peek() {
						open.Set(false)
						retry()
					}
				})
			}()
		})
	})
}
func newMirrorPanel(a *App, sid string) (func(), func()) {
	info := ui.NewSignalFunc(terminal.DockerMirrorInfo{}, nil)
	edit := ui.NewSignal("")
	busy := ui.NewSignal(false)
	var load func()
	load = func() {
		if sid == "" {
			return
		}
		if busy.Peek() {
			return
		}
		busy.Set(true)
		before := edit.Peek()
		go func() {
			var resp terminal.DockerMirrorInfo
			err := a.Client.Post("/api/ssh/docker/mirrors", map[string]string{"session_id": sid}, &resp)
			a.schedule(func() {
				busy.Set(false)
				if err != nil {
					sudoRetry(a, sid, err, load)
					return
				}
				info.Set(resp)
				if edit.Peek() == before {
					edit.Set(strings.Join(resp.RegistryMirrors, "\n"))
				}
			})
		}()
	}
	var save func(bool)
	save = func(restart bool) {
		if busy.Peek() {
			return
		}
		mirrors := mirrorLines(edit.Peek())
		busy.Set(true)
		go func() {
			var resp struct {
				Message string
				Report  *terminal.DockerRestartReport `json:"restart_report"`
			}
			err := a.Client.Post("/api/ssh/docker/mirrors/set", map[string]any{"session_id": sid, "mirrors": mirrors, "restart": restart}, &resp)
			a.schedule(func() {
				busy.Set(false)
				if err != nil {
					sudoRetry(a, sid, err, func() { save(restart) })
					return
				}
				if r := resp.Report; r != nil {
					toolResult("Docker 重启结果", fmt.Sprintf("%s\n重启前 %d    现在运行 %d    已恢复 %d    失败 %d\n\n重启前运行中的容器\n%s\n\n现在运行中的容器\n%s\n\n已恢复\n%s\n\n失败\n%s", resp.Message, len(r.PreviouslyRunning), len(r.CurrentlyRunning), len(r.Restored), len(r.Failed), strings.Join(r.PreviouslyRunning, "、"), strings.Join(r.CurrentlyRunning, "、"), strings.Join(r.Restored, "、"), strings.Join(r.Failed, "、")))
				} else {
					toast(resp.Message)
				}
				load()
			})
		}()
	}
	view := func() {
		ui.Dynamic(func() {
			m := info.Get()
			file := m.ConfigPath
			if file == "" {
				file = "/etc/docker/daemon.json"
			}
			if !m.ConfigExists {
				file += "  不存在（保存时创建）"
			} else if !m.ConfigReadable {
				file += "  无法读取"
			}
			effective := strings.Join(m.EffectiveMirrors, "  ")
			if effective == "" {
				effective = "未配置镜像加速源（使用 Docker Hub 默认地址）"
			}
			ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(12), s.Gap(6), s.Radius(8), s.Background(colSidebar))).Children(func() {
				ui.Text("配置文件    " + file).Style(labelSt)
				ui.Text("当前生效    " + effective).Style(labelSt)
				if len(m.OtherKeys) > 0 {
					ui.Text("其他配置项    " + strings.Join(m.OtherKeys, "、")).Style(subtleSt)
				}
				if len(m.SystemdMirrors) > 0 {
					ui.Text("systemd 配置可能覆盖此设置    " + strings.Join(m.SystemdMirrors, " ")).Style(s.TextColor(colWarningText))
				}
				if m.ConfigExists && !m.ConfigValid {
					ui.Text("现有 daemon.json 不是合法 JSON，请先手动修复后再保存").Style(s.TextColor(colDangerText))
				}
			})
		})
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center))).Children(func() {
			ui.Text("镜像源设置（每行一个地址，如 https://mirror.example.com）").Style(labelSt)
			ui.Spacer()
			dlgDefaultButton("推荐镜像源", showMirrorList)
		})
		ui.TextArea(edit).Style(s.Of(s.Grow(1), s.MinHeight(80), s.Width(s.Fill)))
		ui.Text("保存时仅更新 registry-mirrors 字段并保留其他配置，重启 Docker 后生效。").Style(subtleSt)
		ui.Row().Style(s.Of(s.Width(s.Fill), s.Gap(10))).Children(func() {
			dlgDefaultButton("测试拉取", func() { mirrorTest(a, sid, edit.Peek(), info.Peek().EffectiveMirrors) })
			ui.Spacer()
			blocked := func() bool {
				m := info.Get()
				return busy.Get() || !m.DockerInstalled || m.ConfigExists && (!m.ConfigReadable || !m.ConfigValid)
			}
			dlgDefaultButton("仅保存配置", func() { save(false) }).Disabled(blocked)
			dlgPrimaryButton("保存并重启 Docker", func() {
				confirmDialog(ui.NewSignal(true), "重启 Docker", "保存配置并重启 Docker 将暂时中断容器服务，是否继续？", "保存并重启", func() { save(true) })
			}).Disabled(blocked)
		})
		ui.Dynamic(func() {
			if raw := info.Get().RawConfig; raw != "" {
				ui.Text("当前 daemon.json").Style(labelSt)
				ui.TextArea(ui.NewSignal(raw)).Style(s.Of(s.Width(s.Fill), s.Height(96)))
			}
		})
	}
	return view, load
}

func mirrorTest(a *App, sid, edited string, effective []string) {
	open, tab := ui.NewSignal(true), ui.NewSignal(0)
	image, list := ui.NewSignal("hello-world:latest"), ui.NewSignal(edited)
	busy, stop := ui.NewSignal(false), ui.NewSignal(false)
	msg := ui.NewSignal("尚未开始检测")
	var next func()
	start := func() {
		if busy.Peek() {
			return
		}
		name := strings.TrimSpace(image.Peek())
		if name == "" {
			toast("请输入测试镜像")
			return
		}
		addresses := []string{""}
		if tab.Peek() == 1 {
			addresses = mirrorLines(list.Peek())
		}
		if len(addresses) == 0 {
			toast("请填写镜像源")
			return
		}
		busy.Set(true)
		stop.Set(false)
		i, ok := 0, 0
		details := ""
		next = func() {
			if i >= len(addresses) || stop.Peek() || !open.Peek() {
				busy.Set(false)
				msg.Set(fmt.Sprintf("进度 %d/%d    成功 %d    失败 %d    已跳过 %d\n%s", i, len(addresses), ok, i-ok, len(addresses)-i, details))
				return
			}
			addr := addresses[i]
			msg.Set(fmt.Sprintf("进度 %d/%d    测试中… %s\n%s", i, len(addresses), addr, details))
			go func() {
				url := "/api/ssh/docker/mirrors/test"
				if addr != "" {
					url = "/api/ssh/docker/mirrors/check"
				}
				var resp struct{ Result terminal.DockerPullTestResult }
				err := a.Client.Post(url, map[string]string{"session_id": sid, "image": name, "mirror": addr}, &resp)
				a.schedule(func() {
					result := resp.Result
					state := "失败"
					if err != nil {
						result.Message = err.Error()
					} else if result.OK {
						state = "成功"
						ok++
					}
					details += fmt.Sprintf("\n%s    %s    %d ms    %s", addr, state, result.DurationMS, result.Message)
					i++
					next()
				})
			}()
		}
		next()
	}
	dialogFrameSwitch(open, "测试拉取", pctW(96), 92, tab, []string{"测试镜像拉取", "逐个测试镜像源"}, func() {
		dlgToolbar(func() {
			ui.Text("测试镜像")
			ui.TextInput(image).Style(s.Grow(1))
			ui.Dynamic(func() {
				label := "开始测试"
				if tab.Get() == 1 {
					label = "逐个测试"
				}
				dlgPrimaryButton(label, start).Disabled(busy.Get)
			})
			ui.Show(busy.Get, func() { dlgDefaultButton("停止", func() { stop.Set(true) }) })
		})
		ui.Text("在远程主机实际拉取，成功后自动删除测试镜像。停止后将跳过剩余地址。").Style(subtleSt)
		ui.Dynamic(func() {
			if tab.Get() == 0 {
				v := strings.Join(effective, "  ")
				if v == "" {
					v = "未配置镜像源（直连 Docker Hub）"
				}
				ui.Text("当前生效源    " + v).Style(labelSt)
				return
			}
			dlgToolbar(func() {
				ui.Text("镜像源列表")
				ui.Spacer()
				toolButton("取当前编辑源", func() { list.Set(edited) })
				toolButton("填入推荐源", func() {
					var urls []string
					for _, v := range recommendedMirrors {
						urls = append(urls, v.url)
					}
					list.Set(strings.Join(urls, "\n"))
				})
			})
			ui.TextArea(list).Style(s.Of(s.Width(s.Fill), s.Height(106)))
		})
		ui.TextArea(msg).Style(s.Of(s.Width(s.Fill), s.Grow(1)))
	}, func() { dlgDefaultButton("关闭", func() { open.Set(false) }) })
}
