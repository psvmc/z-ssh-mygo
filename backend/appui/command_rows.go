package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 整个滚动区都能接收拖放，包括行间空隙和列表末尾。落点是插入位置，范围为 0 到 len(rows)。
func commandDropSlot(rows []ui.Element, from int, y float32) int {
	for i, row := range rows {
		b := row.Bounds()
		middle := b.Y + b.H/2
		// 拖到相邻行中央时，优先按拖动方向交换，避免必须越过中心像素。
		if i > from {
			middle -= 6
		} else if i < from {
			middle += 6
		}
		if y < middle {
			return i
		}
	}
	return len(rows)
}

func quickCommandRows(list []quickCommandItem, scroll *ui.ScrollState, reorder func(int64, int64, bool), run func(quickCommandItem), edit func(*quickCommandItem), remove func(quickCommandItem)) {
	rows := make([]ui.Element, len(list))
	slot := ui.NewSignal(-1)
	target := func(src quickCommandItem, at ui.Point) int {
		for i, v := range list {
			if v.ID == src.ID {
				pos := commandDropSlot(rows, i, at.Y)
				if pos == i || pos == i+1 {
					return -1
				}
				return pos
			}
		}
		return -1
	}
	ui.ScrollView().TrackScroll(scroll).Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(4, 12, 12, 12))).
		OnDragOver(func(_ quickCommandItem, over bool) {
			if !over {
				slot.Set(-1)
			}
		}).
		OnDragMove(func(src quickCommandItem, at ui.Point) { slot.Set(target(src, at)) }).
		OnDrop(func(src quickCommandItem, at ui.Point) {
			pos := target(src, at)
			slot.Set(-1)
			if pos < 0 {
				return
			}
			if pos == len(list) {
				reorder(src.ID, list[pos-1].ID, true)
			} else {
				reorder(src.ID, list[pos].ID, false)
			}
		}).Children(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill))).Children(func() {
			for i, v := range list {
				dragging := ui.NewSignal(false)
				hover := ui.NewSignal(false)
				ui.Column().Style(s.Of(s.Width(s.Fill), s.Padding(4, 0))).Children(func() {
					rows[i] = ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(0, 12, 0, 4), s.Gap(8), s.Align(s.Center), s.Radius(8), s.BorderWidth(1),
						s.Dynamic(func() s.Attr {
							if dragging.Get() {
								return s.Of(s.Background(colMuted), s.BorderColor(colBorder), s.Opacity(.55))
							}
							if hover.Get() {
								return s.Of(s.Background(colAccentSoft), s.BorderColor(colAccent))
							}
							return s.Of(s.Background(colSurface), s.BorderColor(colBorder))
						}))).OnHover(hover.Set)
					rows[i].Children(func() {
						var doubleClick bool
						ui.Row().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(6), s.Padding(9, 0), s.Cursor(s.CursorResizeNS))).
							Drag(v).OnDragging(func(active bool) { dragging.Set(active); doubleClick = false }).
							OnPointer(func(e ui.PointerEvent) {
								if e.Kind == ui.PointerPress {
									doubleClick = e.Button == 0 && e.Clicks == 2
								}
							}).
							OnClick(func() {
								if doubleClick {
									run(v)
								}
							}).Children(func() {
							ui.Box().Label("拖拽排序 " + v.Name).Style(s.Of(s.Width(32), s.Height(34), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(6), s.Hover(s.Background(colAccentSoft)))).Tooltip("拖动调整顺序").Children(func() { icon("rank", 17, colTextMuted) })
							ui.Column().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(4))).Children(func() {
								ui.Text(v.Name).Style(s.Of(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(colText), s.SingleLine(true)))
								ui.Text(v.Command).Style(s.Of(monoSt, s.FontSize(12), s.TextColor(colTextMuted), s.SingleLine(true))).Tooltip(v.Command)
							})
						})
						listButton("执行", btnSuccess, func() { run(v) })
						listButton("编辑", btnInfo, func() { edit(&v) })
						listButton("删除", btnDanger, func() { remove(v) })
					})
					ui.Box().Style(s.Of(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(3), s.Radius(2), s.Background(colAccent), s.Dynamic(func() s.Attr {
						if slot.Get() == i {
							return s.Of(s.Top(0), s.Opacity(1))
						}
						if i == len(list)-1 && slot.Get() == len(list) {
							return s.Of(s.Bottom(0), s.Opacity(1))
						}
						return s.Opacity(0)
					})))
				})
			}
		})
	})
}
