package appui

import (
	"maps"
	"time"
)

type connectionTime struct{ When, Millis int64 }
type serverShortcuts struct {
	Pinned map[int64]bool
	Recent map[int64]connectionTime
	Dirs   map[int64][]string
}

func clonePrefs[T any](m map[int64]T) map[int64]T {
	if m == nil {
		return make(map[int64]T)
	}
	return maps.Clone(m)
}
func (a *App) recordConnection(id int64, d time.Duration) {
	p := a.shortcuts.Peek()
	p.Recent = clonePrefs(p.Recent)
	p.Recent[id] = connectionTime{time.Now().UnixMilli(), d.Milliseconds()}
	a.shortcuts.Set(p)
	a.saveLayout()
}
func (a *App) togglePin(id int64) {
	p := a.shortcuts.Peek()
	p.Pinned = clonePrefs(p.Pinned)
	if p.Pinned[id] {
		delete(p.Pinned, id)
	} else {
		p.Pinned[id] = true
	}
	a.shortcuts.Set(p)
	a.saveLayout()
}
