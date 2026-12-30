package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 下拉选择、操作菜单和右键菜单使用相同的面板和行间距。
func styleMenu(m *ui.Menu) {
	m.Style(s.Padding(5), s.Radius(10), s.Background(colElevated), s.BorderColor(colBorder),
		s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: colShadowLG}))
	m.ItemStyle(s.MinHeight(32), s.Padding(5, 10), s.Radius(6), s.Align(s.Center), s.Justify(s.Start),
		s.TextAlign(s.Start), s.FontSize(13), s.Cursor(s.CursorPointer))
	m.SeparatorStyle(s.Margin(5, 8), s.Background(colBorder))
	m.MaxWidth(380)
}

func actionMenu(label string, size buttonSize, build func(*ui.Menu)) ui.Element {
	return ui.PopoverMenuButton(label, func(m *ui.Menu) { styleMenu(m); build(m) }).
		Style(buttonStyle(btnDefault, size), s.Justify(s.Start), s.TextAlign(s.Start), s.Gap(5))
}

func dlgSelect(value *ui.Signal[string], options, labels []string, width float32) ui.Element {
	open := ui.NewSignal(false)
	labelAt := func(i int) string {
		if i < len(labels) {
			return labels[i]
		}
		return options[i]
	}
	display := func() string {
		current := value.Get()
		for i, key := range options {
			if key == current {
				return labelAt(i)
			}
		}
		return current
	}
	size := s.Width(s.Fill)
	if width > 0 {
		size = s.Of(s.Width(width), s.Shrink(0))
	}
	trigger := ui.Row().Style(s.Of(size, s.MinWidth(0), s.Height(32), s.Gap(6), s.Padding(0, 10), s.Align(s.Center), s.Justify(s.Start),
		s.Background(colSurface), s.Radius(8), s.BorderWidth(1), s.BorderColor(colBorder), s.Cursor(s.CursorPointer),
		s.Hover(s.BorderColor(colAccent)), s.Dynamic(func() s.Attr {
			if open.Get() {
				return s.Of(s.BorderColor(colAccent), s.Background(colAccentSoft))
			}
			return s.Of()
		}))).Children(func() {
		ui.Text(display).Style(s.Of(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextAlign(s.Start), s.FontSize(13), s.TextColor(colText)))
		icon("chevron-down", 14, colTextMuted).Style(s.Shrink(0))
	})
	return trigger.PopoverMenuButton(func(m *ui.Menu) {
		styleMenu(m)
		w := max(float32(128), trigger.Bounds().W)
		m.MaxWidth(w).Style(s.MinWidth(w), s.MaxHeight(310))
		current := value.Peek()
		for i, key := range options {
			label := labelAt(i)
			item := m.Item(label).OnClick(func() { value.Set(key) })
			if float32(len([]rune(label)))*13 > w-48 {
				item.Tooltip(label)
			}
			if key == current {
				item.Content(func(state ui.MenuItemContent) {
					ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Gap(4), s.Dynamic(func() s.Attr {
						if state.Highlighted.Get() {
							return s.TextColor(colAccentWhite)
						}
						return s.TextColor(buttonColors[btnSuccess].text)
					}))).Children(func() {
						ui.Text(label).Style(s.Of(s.MinWidth(0), s.Grow(1), s.SingleLine(true), s.TextAlign(s.Start), s.FontWeight(s.Semibold)))
						ui.Text("✓").Style(s.Shrink(0))
					})
				})
			}
		}
	}, ui.PopoverMenuButtonOptions{Open: open, Placement: ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 5}})
}
