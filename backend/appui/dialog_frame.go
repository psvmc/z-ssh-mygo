package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dlgWidth 参考 el-dialog width：固定像素或窗口宽度百分比。
type dlgWidth struct {
	px  float32
	per float32
}

func pxW(v float32) dlgWidth  { return dlgWidth{px: v} }
func pctW(v float32) dlgWidth { return dlgWidth{per: v} }
func (w dlgWidth) attr() s.Attr {
	if w.per > 0 {
		return s.Width(s.Percent(w.per))
	}
	return s.Width(s.Px(w.px))
}

type dialogFrameOpts struct {
	open    *ui.Signal[bool]
	title   string
	width   dlgWidth
	height  float32 // 占窗口高度百分比；0 表示跟随内容
	header  func()
	body    func()
	footer  func()
	bodyPad float32
	// stretchBody 为 true 时内容区不滚动，由内容自己撑满（如左右分栏面板）。
	stretchBody bool
}

func dialogFrameContract(o dialogFrameOpts) {
	ui.Dialog(o.open, func(panel ui.Element) {
		st := s.Of(o.width.attr(), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG}))
		if o.height > 0 {
			st = s.Of(st, s.Height(s.Percent(o.height)))
		}
		panel.Style(st)

		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Gap(8),
			s.Align(s.Center), s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(colBorder), s.Shrink(0))).Children(func() {
			if o.header != nil {
				o.header()
			} else {
				ui.Text(o.title).Style(s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText)))
			}
		})

		pad := o.bodyPad
		if pad == 0 {
			pad = 20
		}
		bodyStyle := s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(pad), s.Gap(12),
			s.Overflow(s.Scroll))
		if o.stretchBody {
			bodyStyle = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(pad), s.Gap(12),
				s.Overflow(s.Clip))
		}
		ui.Column().Style(bodyStyle).Children(o.body)

		if o.footer != nil {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Align(s.Center),
				s.Justify(s.End), s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0),
				s.BorderColor(colBorder), s.Shrink(0))).Children(o.footer)
		}
	})
}

// dialogFrame 普通标题弹窗。
func dialogFrame(open *ui.Signal[bool], title string, width dlgWidth, height float32, body func(), footer func()) {
	dialogFrameContract(dialogFrameOpts{open: open, title: title, width: width, height: height, body: body, footer: footer})
}

// dialogFrameSwitch 参考 dialog-switch-header：标题固定在左，居中放分段标签。
func dialogFrameSwitch(open *ui.Signal[bool], title string, width dlgWidth, height float32,
	tabs *ui.Signal[int], labels []string, body func(), footer func()) {
	dialogFrameContract(dialogFrameOpts{
		open: open, width: width, height: height,
		header: func() {
			ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 28, 0, 0))).Children(func() {
				ui.Box().Style(s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Align(s.Center))).
					Children(func() {
						ui.Text(title).Style(s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText), s.NoWrap(true)))
					})
				segmentedTabs(tabs, labels)
			})
		},
		body: body, footer: footer,
	})
}

// segmentedTabs 参考 .file-migrate-mode__switch。
func segmentedTabs(sel *ui.Signal[int], labels []string) {
	ui.Row().Style(s.Of(s.Gap(2), s.Padding(3), s.Radius(10), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Background(colMuted))).Children(func() {
		for i, label := range labels {
			i, label := i, label
			active := func() bool { return sel.Get() == i }
			ui.Box().Style(s.Of(s.Height(28), s.Padding(0, 14), s.MinWidth(88), s.Radius(7), s.Align(s.Center),
				s.Justify(s.Center), s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
					if active() {
						return s.Of(s.Background(colAccent), s.TextColor(colAccentWhite))
					}
					return s.Of(s.Background(s.Transparent), s.TextColor(colTextMuted))
				}))).OnClick(func() { sel.Set(i) }).Children(func() {
				ui.Text(label).Style(s.Of(s.FontSize(13), s.NoWrap(true), s.Dynamic(func() s.Attr {
					if active() {
						return s.Of(s.FontWeight(s.Medium), s.TextColor(colAccentWhite))
					}
					return s.TextColor(colTextMuted)
				})))
			})
		}
	})
}

// dlgToolbar 参考 .dialog-toolbar。
func dlgToolbar(content func()) ui.Element {
	return ui.Row().Style(s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Align(s.Center),
		s.Radius(8), s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder), s.Shrink(0))).Children(content)
}

// dlgToolbarMain 工具栏左侧增长区。
func dlgToolbarMain(content func()) ui.Element {
	return ui.Row().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Gap(12), s.Align(s.Center))).Children(content)
}

// dlgSearchInput 带搜索图标的输入框（高 32、圆角 8、白底边框）。
func dlgSearchInput(value *ui.Signal[string], placeholder string, width float32) ui.Element {
	style := s.Of(s.Height(32), s.Radius(8), s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.Gap(6), s.Padding(0, 8), s.Align(s.Center))
	if width > 0 {
		style = s.Of(style, s.Width(width))
	} else {
		style = s.Of(style, s.Grow(1), s.MinWidth(120))
	}
	return ui.Row().Style(style).Children(func() {
		icon("search", 14, colTextMuted)
		ui.TextInput(value).Placeholder(placeholder).
			Style(s.Of(s.Grow(1), s.MinWidth(0), s.BorderWidth(0), s.Background(s.Transparent), s.Padding(0)))
	})
}

// dlgSelect 参考 el-select：32 高圆角 8 白底边框，带下拉箭头。
func dlgSelect(value *ui.Signal[string], options []string, labels []string, width float32) ui.Element {
	open := ui.NewSignal(false)
	display := func() string {
		v := value.Get()
		for i, o := range options {
			if o == v && i < len(labels) {
				return labels[i]
			}
		}
		return v
	}
	triggerStyle := s.Of(s.Height(32), s.Radius(8), s.Background(colSurface), s.BorderWidth(1),
		s.BorderColor(colBorder), s.Padding(0, 10), s.Gap(8), s.Align(s.Center),
		s.Cursor(s.CursorPointer))
	if width > 0 {
		triggerStyle = s.Of(triggerStyle, s.Width(width))
	} else {
		triggerStyle = s.Of(triggerStyle, s.Width(s.Fill), s.MinWidth(0))
	}
	trigger := ui.Row().Style(triggerStyle).OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
		ui.Text(display).Style(s.Of(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.SingleLine(true), s.TextColor(colText)))
		icon("chevron-down", 14, colTextMuted)
	})
	ui.Popover(trigger, open, func(panel ui.Element) {
		panelStyle := s.Of(s.Padding(4), s.Radius(8), s.Background(colElevated),
			s.BorderWidth(1), s.BorderColor(colBorder), s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: colShadowLG}))
		if width > 0 {
			panelStyle = s.Of(panelStyle, s.Width(width))
		}
		panel.Style(panelStyle)
		for i, o := range options {
			i, o := i, o
			lbl := o
			if i < len(labels) {
				lbl = labels[i]
			}
			ui.Box().Style(s.Of(s.Height(32), s.Padding(0, 10), s.Radius(6), s.Align(s.Center),
				s.Cursor(s.CursorPointer), s.Background(s.Transparent))).OnClick(func() {
				value.Set(o)
				open.Set(false)
			}).Children(func() {
				ui.Text(lbl).Style(s.Of(s.FontSize(13), s.TextColor(colText)))
			})
		}
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 4, MatchWidth: true})
	return trigger
}

// dlgPrimaryButton 主色按钮。
func dlgPrimaryButton(label string, onClick func()) ui.Element {
	return ui.PrimaryButton(label).Style(s.Of(s.Height(32), s.Padding(0, 14), s.FontSize(13), s.Radius(7),
		s.Background(colAccent), s.TextColor(colAccentWhite), s.Cursor(s.CursorPointer))).OnClick(onClick)
}

// dlgDefaultButton 默认按钮（白底边框）。
func dlgDefaultButton(label string, onClick func()) ui.Element {
	return ui.Button(label).Style(s.Of(s.Height(32), s.Padding(0, 14), s.FontSize(13), s.Radius(7),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder), s.TextColor(colText),
		s.Cursor(s.CursorPointer))).OnClick(onClick)
}

// dlgSuccessButton 成功按钮（绿色实心）。
func dlgSuccessButton(label string, onClick func()) ui.Element {
	return ui.Button(label).Style(s.Of(s.Height(32), s.Padding(0, 14), s.FontSize(13), s.Radius(7),
		s.Background(colAccent), s.TextColor(colAccentWhite), s.Cursor(s.CursorPointer))).OnClick(onClick)
}

// dlgDangerButton 危险按钮（红字白底）。
func dlgDangerButton(label string, onClick func()) ui.Element {
	return ui.Button(label).Style(s.Of(s.Height(32), s.Padding(0, 14), s.FontSize(13), s.Radius(7),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colDangerText), s.TextColor(colDangerText),
		s.Cursor(s.CursorPointer))).OnClick(onClick)
}

// dlgTag 参考 el-tag size=small。
func dlgTag(label string, fg, bg s.Color) ui.Element {
	return ui.Box().Style(s.Of(s.Padding(2, 8), s.Radius(4), s.Background(bg), s.Align(s.Center), s.Justify(s.Center))).
		Children(func() {
			ui.Text(label).Style(s.Of(s.FontSize(11), s.TextColor(fg)))
		})
}

// dlgEmpty 参考 el-empty：图标/文字居中。
func dlgEmpty(desc string) ui.Element {
	return ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(10), s.Padding(24, 0))).
		Children(func() {
			ui.Text(desc).Style(s.Of(s.FontSize(13), s.TextColor(colTextMuted)))
		})
}

// dlgTableWrap 参考 .dialog-table-wrap：1px 边框、8 圆角、白底、可滚动。
func dlgTableWrap(content func()) ui.Element {
	return ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Radius(8),
		s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSurface), s.Overflow(s.Clip))).Children(content)
}
