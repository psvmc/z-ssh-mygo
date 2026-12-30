package appui

import (
	"errors"
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"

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
	status := ui.NewSignal("等待读取配置")
	loaded := ui.NewSignal(false)
	closed := false
	ui.OnCleanup(func() { closed = true })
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
		preserve := mirrorDirty(before, info.Peek())
		status.Set("正在读取配置…")
		go func() {
			var resp terminal.DockerMirrorInfo
			err := a.Client.Post("/api/ssh/docker/mirrors", map[string]string{"session_id": sid}, &resp)
			a.schedule(func() {
				if closed {
					return
				}
				busy.Set(false)
				if err != nil {
					status.Set("读取失败 · " + err.Error())
					loaded.Set(false)
					sudoRetry(a, sid, err, load)
					return
				}
				info.Set(resp)
				status.Set("")
				loaded.Set(true)
				if !preserve && edit.Peek() == before {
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
		if restart {
			status.Set("正在保存配置并重启 Docker…")
		} else {
			status.Set("正在保存配置…")
		}
		busy.Set(true)
		go func() {
			var resp struct {
				Message string
				Report  *terminal.DockerRestartReport `json:"restart_report"`
			}
			err := a.Client.Post("/api/ssh/docker/mirrors/set", map[string]any{"session_id": sid, "mirrors": mirrors, "restart": restart}, &resp)
			a.schedule(func() {
				if closed {
					return
				}
				busy.Set(false)
				if err != nil {
					status.Set("保存失败 · " + err.Error())
					sudoRetry(a, sid, err, func() { save(restart) })
					return
				}
				m := info.Peek()
				m.RegistryMirrors = mirrors
				info.Set(m)
				if r := resp.Report; r != nil {
					toolResult("Docker 重启结果", fmt.Sprintf("%s\n重启前 %d    现在运行 %d    已恢复 %d    失败 %d\n\n重启前运行中的容器\n%s\n\n现在运行中的容器\n%s\n\n已恢复\n%s\n\n失败\n%s", resp.Message, len(r.PreviouslyRunning), len(r.CurrentlyRunning), len(r.Restored), len(r.Failed), strings.Join(r.PreviouslyRunning, "、"), strings.Join(r.CurrentlyRunning, "、"), strings.Join(r.Restored, "、"), strings.Join(r.Failed, "、")))
				} else {
					toast(resp.Message)
				}
				load()
			})
		}()
	}
	view := func() { mirrorSettings(a, sid, info, edit, busy, loaded, status, load, save) }
	return view, load
}
