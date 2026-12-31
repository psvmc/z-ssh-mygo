package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"slices"
	"strconv"
	"time"
	"z-ssh-mygo/backend/internal/terminal"
)

const tabLimit = 5

func (a *App) tabBar() {
	bar := ui.Row().Style(tabBarSt)
	size := bar.Size()
	bar.Children(func() {
		ui.Dynamic(func() {
			tabs := a.TerminalTabs.Get()
			active := a.ActiveTab.Get()
			tabButton(a.ActiveTab, "main", "服务器列表", false, wrapIcon(iconMonitorSVG), func() { a.ActiveTab.Set("main") }, nil).PopoverMenu(a.tabMenu(nil))
			hidden := overflowTabs(tabs, active, size.Get().Width)
			for _, t := range tabs {
				if hidden[t.ID] {
					continue
				}
				target := ui.NewSignal(false)
				tabButton(a.ActiveTab, t.ID, t.ServerName, true, wrapIcon(iconConnectionSVG), func() { a.ActiveTab.Set(t.ID) }, func() { a.closeTerminalTab(t.ID) }).PopoverMenu(a.tabMenu(t)).Drag(t).OnDragOver(func(src *TerminalTab, over bool) { target.Set(over && src != t) }).Style(s.Dynamic(func() s.Attr {
					if target.Get() {
						return s.Of(s.BorderColor(colAccent), s.Background(colAccentSoft))
					}
					return s.Of()
				})).OnDrop(func(src *TerminalTab, _ ui.Point) { target.Set(false); a.moveTab(src, t) })
			}
			if len(hidden) > 0 {
				ui.Spacer()
				actionMenu("更多 "+strconv.Itoa(len(hidden)), btnToolbar, func(m *ui.Menu) {
					for _, t := range tabs {
						if hidden[t.ID] {
							m.Item(t.ServerName).OnClick(func() { a.ActiveTab.Set(t.ID) })
							m.Item("关闭 " + t.ServerName).OnClick(func() { a.closeTerminalTab(t.ID) })
						}
					}
				})
			}
		})
	})
}

func overflowTabs(tabs []*TerminalTab, active string, w float32) map[string]bool {
	hidden := map[string]bool{}
	width := func(t *TerminalTab) float32 {
		var text float32
		for _, r := range t.ServerName {
			if r < 128 {
				text += 8
			} else {
				text += 14
			}
		}
		return 70 + min(text, 160)
	}
	total := float32(150)
	for _, t := range tabs {
		total += width(t)
	}
	if w <= 0 || total <= w {
		return hidden
	}
	left := w - 150 - 85
	for _, t := range tabs {
		if t.ID == active {
			left -= width(t)
		}
	}
	for _, t := range tabs {
		if t.ID != active {
			if width(t) > left {
				hidden[t.ID] = true
			} else {
				left -= width(t)
			}
		}
	}
	return hidden
}

func (a *App) tabMenu(target *TerminalTab) func(*ui.Menu) {
	return func(m *ui.Menu) {
		styleMenu(m)
		tabs := a.TerminalTabs.Peek()
		i := slices.Index(tabs, target)
		bulk := func(label string, group []*TerminalTab) {
			m.Item(label).Disabled(len(group) == 0).OnClick(func() { a.closeTabs(group) })
		}
		if i >= 0 {
			bulk("关闭其他标签", slices.Delete(slices.Clone(tabs), i, i+1))
		}
		bulk("关闭左侧标签", tabs[:max(0, i)])
		bulk("关闭右侧标签", tabs[i+1:])
		var same []*TerminalTab
		for _, t := range tabs {
			if target != nil && t.ServerID == target.ServerID {
				same = append(same, t)
			}
		}
		bulk("关闭同服务器标签", same)
		m.Item("复制").Disabled(target == nil || len(tabs) >= tabLimit).OnClick(func() { a.openAfter(target.ServerID, target.ServerName, target) })
		m.Separator()
		bulk("关闭所有标签", tabs)
	}
}
func (a *App) moveTab(src, dst *TerminalTab) {
	tabs := slices.Clone(a.TerminalTabs.Peek())
	i, j := slices.Index(tabs, src), slices.Index(tabs, dst)
	if i < 0 || j < 0 || i == j {
		return
	}
	a.TerminalTabs.Set(slices.Insert(slices.Delete(tabs, i, i+1), j, src))
}
func (a *App) closeTerminalTab(id string) {
	for _, t := range a.TerminalTabs.Peek() {
		if t.ID == id {
			a.closeTabs([]*TerminalTab{t})
			return
		}
	}
}
func (a *App) closeTabs(group []*TerminalTab) {
	active := a.ActiveTab.Peek()
	removed := false
	next := "main"
	var keep []*TerminalTab
	for _, t := range a.TerminalTabs.Peek() {
		if slices.Contains(group, t) {
			if active == t.ID {
				removed = true
			}
			t.close(a)
			continue
		}
		if removed && next == "main" {
			next = t.ID
		}
		keep = append(keep, t)
	}
	a.TerminalTabs.Set(keep)
	if removed {
		a.ActiveTab.Set(next)
	}
}

func (a *App) openTerminalTab(id int64, name string) { a.openAfter(id, name, nil) }
func (a *App) openAfter(id int64, name string, after *TerminalTab) {
	tabs := a.TerminalTabs.Peek()
	if len(tabs) >= tabLimit {
		toast("最多同时打开 5 个服务器标签，请先关闭部分标签")
		return
	}
	t := newTerminalTab(terminal.NewSessionID(id), id, name, "", "", nil)
	t.AuthMethod.Set(a.selectedServer(id).AuthMethod)
	t.Status.Set("connecting")
	at := len(tabs)
	if i := slices.Index(tabs, after); i >= 0 {
		at = i + 1
	}
	a.TerminalTabs.Set(slices.Insert(slices.Clone(tabs), at, t))
	a.ActiveTab.Set(t.ID)
	a.connectTab(t)
}

func (t *TerminalTab) cancelRetry() {
	if t.retryTimer != nil {
		t.retryTimer.Stop()
		t.retryTimer = nil
	}
	t.retryGeneration++
	t.countdown.Set(0)
}
func (a *App) retryLater(t *TerminalTab) {
	t.cancelRetry()
	gen := t.retryGeneration
	var tick func(int)
	tick = func(n int) {
		if gen != t.retryGeneration || t.Status.Peek() != "disconnected" || !slices.Contains(a.TerminalTabs.Peek(), t) {
			return
		}
		t.countdown.Set(n)
		if n == 0 {
			a.reconnectTerminal(t)
			return
		}
		t.retryTimer = time.AfterFunc(time.Second, func() { a.schedule(func() { tick(n - 1) }) })
	}
	tick(5)
}
func (a *App) reconnectTerminal(t *TerminalTab) {
	if st := t.Status.Peek(); st == "reconnecting" || st == "connecting" {
		return
	}
	t.close(a)
	t.Status.Set("reconnecting")
	t.Files.Set(nil)
	t.Selected.Set("")
	t.fileHighlight.Set("")
	t.Screen.mu.Lock()
	t.Screen.alternate(false)
	t.Screen.state, t.Screen.pending, t.Screen.showCur = 0, nil, true
	t.Screen.sgr(nil)
	t.Screen.mu.Unlock()
	t.clearScreen()
	a.connectTab(t)
}

func (a *App) connectTab(t *TerminalTab) {
	started := time.Now()
	go func() {
		var resp struct {
			SessionID  string `json:"session_id"`
			Home       string `json:"home_path"`
			AuthMethod string `json:"auth_method"`
		}
		err := a.Client.Post("/api/connect-terminal?id="+strconv.FormatInt(t.ServerID, 10), nil, &resp)
		if err != nil {
			a.schedule(func() {
				if slices.Contains(a.TerminalTabs.Peek(), t) {
					t.Status.Set("error")
					toastError(err)
				}
			})
			return
		}
		stream, err := a.SSH.NativeStream(resp.SessionID)
		a.schedule(func() {
			if !slices.Contains(a.TerminalTabs.Peek(), t) {
				if stream != nil {
					go stream.Close()
				}
				return
			}
			if err != nil {
				t.Status.Set("error")
				toastError(err)
				return
			}
			t.SessionID = resp.SessionID
			t.CloseFn = func() { go stream.Close() }
			t.HomePath = resp.Home
			t.AuthMethod.Set(resp.AuthMethod)
			t.Path.Set(resp.Home)
			t.Status.Set("connected")
			a.recordConnection(t.ServerID, time.Since(started))
			a.startNativeReader(t, stream)
			if t.currentCols > 0 {
				go a.SSH.ResizeNative(resp.SessionID, t.currentRows, t.currentCols)
			}
			if t.ShowFiles.Peek() {
				t.refreshFiles(a)
			}
		})
	}()
}
