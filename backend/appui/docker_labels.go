package appui

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func dockerLabelsDialog(a *App, t *TerminalTab, sid string, v dockerService) {
	open := ui.NewSignal(true)
	dialogWithClose(open, func(p ui.Element) {
		labels := ui.NewSignalFunc(map[string]string{}, nil)
		busy := ui.NewSignal(false)
		failure := ui.NewSignal("")
		closed := false
		ui.OnCleanup(func() { closed = true })
		load := func() {
			if closed || busy.Peek() {
				return
			}
			if sid == "" || t.SessionID != sid {
				failure.Set("连接已变更，请重新打开 Docker 管理")
				return
			}
			busy.Set(true)
			failure.Set("")
			go func() {
				var resp struct{ Data map[string]string }
				err := a.Client.Get(withQuery("/api/ssh/docker/labels", map[string]string{"session_id": sid, "id": v.ID, "kind": v.Kind}), &resp)
				a.schedule(func() {
					if closed {
						return
					}
					busy.Set(false)
					if t.SessionID != sid {
						failure.Set("连接已变更，请重新打开 Docker 管理")
						return
					}
					if err != nil {
						failure.Set(err.Error())
						return
					}
					labels.Set(resp.Data)
				})
			}()
		}
		a.dockerLabelsView(p, v, labels, busy, failure, load)
		openLoad(load)
	})
}

var dockerLabelKeywords = []string{"", "traefik", "rule", "working_dir", "network", "port"}

func (a *App) dockerLabelFilters(query *ui.Signal[string]) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Wrap(true), s.Align(s.Center), s.Gap(6), s.Shrink(0))).Children(func() {
		ui.Text("快捷筛选").Style(subtleSt)
		for _, word := range dockerLabelKeywords {
			label := word
			if word == "" {
				label = "全部"
			}
			active := func() bool { return strings.EqualFold(strings.TrimSpace(query.Get()), word) }
			listButton(label, btnDefault, func() {
				next := word
				if active() {
					next = ""
				}
				query.Set(next)
				if next != a.dockerLabelFilter {
					a.dockerLabelFilter = next
					a.saveLayout()
				}
			}).Style(s.Dynamic(func() s.Attr {
				if active() {
					return buttonStyle(btnSuccess, btnList)
				}
				return buttonStyle(btnDefault, btnList)
			}))
		}
	})
}

func (a *App) dockerLabelsView(p ui.Element, v dockerService, labels *ui.Signal[map[string]string], busy *ui.Signal[bool], failure *ui.Signal[string], load func()) {
	initial := a.dockerLabelFilter
	if !slices.Contains(dockerLabelKeywords, initial) {
		initial = ""
	}
	query := ui.NewSignal(initial)
	p.Style(s.Of(dialogSt, s.Width(860), s.MaxWidth(s.Percent(94)), s.Height(s.Percent(90)), s.MaxHeight(880)))
	ui.Row().Style(s.Of(dialogHeaderSt, s.Justify(s.Start))).Children(func() {
		ui.Text("查看标签").Style(titleSt)
		kind := "容器"
		if v.Kind == "swarm" {
			kind = "Swarm 容器模板"
		}
		dlgTag(kind, colInfoText, colInfoSoft)
		ui.Text(v.Name).Style(s.Of(subtleSt, s.MinWidth(0), s.SingleLine(true))).Tooltip(v.Name)
	})
	ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(16), s.Gap(12))).Children(func() {
		dlgToolbar(func() {
			dlgSearchInput(query, "搜索标签键或值", 0)
			dlgDefaultButton("刷新", load).Disabled(busy.Get)
			dlgDefaultButton("复制全部 JSON", func() {
				data, _ := json.MarshalIndent(labels.Peek(), "", "  ")
				ui.Current().WriteClipboard(string(data))
				toast("已复制全部标签")
			}).Disabled(func() bool { return busy.Get() || failure.Get() != "" || len(labels.Get()) == 0 })
		})
		ui.Dynamic(func() {
			if busy.Get() {
				dlgEmpty("正在读取标签…")
				return
			}
			if msg := failure.Get(); msg != "" {
				dlgEmpty(msg)
				return
			}
			data := labels.Get()
			if len(data) == 0 {
				dlgEmpty("未设置容器标签")
				return
			}
			a.dockerLabelFilters(query)
			keys := slices.Sorted(maps.Keys(data))
			q := strings.ToLower(strings.TrimSpace(query.Get()))
			keys = slices.DeleteFunc(keys, func(k string) bool {
				return !strings.Contains(strings.ToLower(k), q) && !strings.Contains(strings.ToLower(data[k]), q)
			})
			if len(keys) == 0 {
				dlgEmpty("没有匹配的标签")
				return
			}
			ui.Textf("显示 %d / %d 个标签", len(keys), len(data)).Style(subtleSt)
			dlgTableWrap(func() {
				ui.ScrollView().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
					for _, k := range keys {
						value := data[k]
						ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 14), s.Align(s.Center), s.Gap(12), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder), s.Hover(s.Background(colTableHover)))).Children(func() {
							ui.Column().Style(s.Of(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Gap(6))).Children(func() {
								ui.Text(k).Style(s.Of(subtleSt, s.Width(s.Fill))).Tooltip(k)
								if value == "" {
									ui.Text("（空值）").Style(subtleSt)
								} else {
									ui.Text(value).Style(s.Of(s.Width(s.Fill), s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(colText))).Tooltip(value)
								}
							})
							toolCopy("复制键", k)
							toolCopy("复制值", value)
						})
					}
				})
			})
		})
	})
}
