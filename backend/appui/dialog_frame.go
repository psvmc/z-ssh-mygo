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
	open        *ui.Signal[bool]
	title       string
	width       dlgWidth
	height      float32 // 占窗口高度百分比；0 表示跟随内容
	header      func()
	body        func()
	actions     func()
	bodyPad     float32
	limitHeight float32 // 大屏下的最大高度，单位为逻辑像素
	// stretchBody 为 true 时内容区不滚动，由内容自己撑满（如左右分栏面板）。
	stretchBody bool
}

func dialogFrameContract(o dialogFrameOpts) {
	dialogWithClose(o.open, func(panel ui.Element) {
		st := s.Of(o.width.attr(), s.MaxWidth(s.Percent(96)), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
			s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
			s.Shadow(s.BoxShadow{Y: 12, Blur: 40, Color: colShadowLG}))
		if o.height > 0 {
			st = s.Of(st, s.Height(s.Percent(o.height)))
			if o.limitHeight > 0 {
				st = s.Of(st, s.MaxHeight(o.limitHeight))
			}
		} else {
			st = s.Of(st, s.MaxHeight(s.Percent(92)))
		}
		panel.Style(st)

		ui.Row().Style(s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 48, 16, 20), s.Gap(8),
			s.Align(s.Center), s.Background(colSidebar), dialogHeaderDivider, s.Shrink(0))).Children(func() {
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
		formFooter(o.actions)
	})
}

// dialogFrame 普通标题弹窗。
func dialogFrame(open *ui.Signal[bool], title string, width dlgWidth, height float32, body func(), actions func()) {
	dialogFrameContract(dialogFrameOpts{open: open, title: title, width: width, height: height, body: body, actions: actions})
}

func boundedDialog(open *ui.Signal[bool], title string, width, height float32, body, actions func()) {
	dialogFrameContract(dialogFrameOpts{open: open, title: title, width: pxW(width), height: 88, limitHeight: height, bodyPad: 16, body: body, actions: actions})
}

// dialogFrameSwitch 参考 dialog-switch-header：标题固定在左，居中放分段标签。
func dialogFrameSwitch(open *ui.Signal[bool], title string, width dlgWidth, height float32,
	tabs *ui.Signal[int], labels []string, body func(), actions func()) {
	dialogFrameContract(dialogFrameOpts{
		open: open, width: width, height: height,
		header: func() {
			centeredDialogTabs(title, tabs, labels)
		},
		body: body, actions: actions,
	})
}

// 标题栏左侧留白 20，右侧为关闭按钮留 48。补齐左侧，使标签组相对整个弹窗居中。
func centeredDialogTabs(title string, tabs *ui.Signal[int], labels []string) {
	ui.Row().Style(s.Of(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 0, 0, 28))).Children(func() {
		ui.Column().Style(s.Of(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Bottom(0), s.Justify(s.Center))).Children(func() {
			ui.Text(title).Style(s.Of(titleSt, s.NoWrap(true)))
		})
		segmentedTabs(tabs, labels)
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
		ui.Show(func() bool { return value.Get() != "" }, func() {
			ui.ButtonBase().Label("清空搜索").Tooltip("清空搜索").Style(s.Width(18), s.Height(18), s.Radius(9), s.Cursor(s.CursorPointer), s.Hover(s.Background(colMuted))).OnClick(func() { value.Set("") }).Children(func() { drawerGlyph(iconCloseSVG, 12, colTextMuted) })
		})
	})
}

// dlgPrimaryButton 主色按钮。
func dlgPrimaryButton(label string, onClick func()) ui.Element {
	return actionButton(label, btnPrimary, btnRegular, onClick)
}

// dlgDefaultButton 默认按钮（白底边框）。
func dlgDefaultButton(label string, onClick func()) ui.Element {
	return actionButton(label, btnDefault, btnRegular, onClick)
}

// dlgSuccessButton 成功按钮（浅绿底）。
func dlgSuccessButton(label string, onClick func()) ui.Element {
	return actionButton(label, btnSuccess, btnRegular, onClick)
}

// dlgDangerButton 危险按钮（浅红底）。
func dlgDangerButton(label string, onClick func()) ui.Element {
	return actionButton(label, btnDanger, btnRegular, onClick)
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

var (
	dialogRowHover    = s.LightDark(s.Hex("#ebf8f0"), s.Hex("#2b3e3e"))
	dialogRowSelected = s.LightDark(s.Hex("#dcf6e6"), s.Hex("#305149"))
	dialogRowStyle    = s.Of(s.BorderWidth(0, 0, .5, 0),
		s.BorderColor(s.LightDark(s.Hex("#edf0f4"), s.Hex("#343e48"))),
		s.Hover(s.Background(dialogRowHover)))
)

// 普通行高 40，多行内容可按需覆盖。仅已有选择行为的表格会显示选中背景。
func dialogTable[T any, K comparable, V ui.ListValue[T]](items V, key func(T) K, columns []ui.TableColumn, cell func(T, int)) *ui.TableElement[T, K] {
	table := ui.Table(items, key, columns, cell).RowHeight(40)
	table.HeaderCell(func(header ui.Element, col int) {
		header.Style(s.Background(colSidebar), s.FontWeight(s.Semibold))
	})
	// SelectionColor 会用原始行样式重建选中态，必须先配置，再追加分割线和悬停色。
	table.Rows.SelectionColor(dialogRowSelected).RowStyle(dialogRowStyle)
	return table
}

// dlgTableWrap 参考 .dialog-table-wrap：1px 边框、8 圆角、白底、可滚动。
func dlgTableWrap(content func()) ui.Element {
	return ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Radius(8),
		s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSurface), s.Overflow(s.Clip))).Children(content)
}

// dialogHeaderIcon 弹窗标题栏左侧图标底座：与触发按钮同色系的圆角底色 + 图标。
func dialogHeaderIcon(glyph *ui.SVG, kind buttonKind) ui.Element {
	fg, bg := buttonColors[kind].text, buttonColors[kind].fill
	return ui.Box().Style(s.Of(s.Width(30), s.Height(30), s.Shrink(0), s.Radius(8), s.Background(bg), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
		drawerGlyph(glyph, 17, fg)
	})
}

// dialogHeaderTitle 在当前标题栏行内追加图标与标题（用于自定义 header 回调）。
func dialogHeaderTitle(glyph *ui.SVG, kind buttonKind, title string) {
	dialogHeaderIcon(glyph, kind)
	ui.Text(title).Style(s.Of(titleSt, s.SingleLine(true))).Tooltip(title)
}

// dialogTitleHeader 带按钮同款图标的弹窗标题栏。
func dialogTitleHeader(glyph *ui.SVG, kind buttonKind, title string) ui.Element {
	return ui.Row().Style(dialogHeaderSt, s.Justify(s.Start), s.Gap(10)).Children(func() {
		dialogHeaderTitle(glyph, kind, title)
	})
}

// 关闭按钮在内容之后绘制，独立于标题栏布局和可滚动内容。
func dialogCloseButton(dismiss func()) {
	ui.ButtonBase().Label("关闭弹窗").Tooltip("关闭").Style(s.Of(
		s.Position(s.Absolute), s.Top(13), s.Right(14), s.Width(30), s.Height(30),
		s.Radius(7), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorPointer),
		s.Background(s.Transparent), s.Hover(s.Background(colDangerSoft)), s.Pressed(s.Background(colDangerHover)),
	)).OnClick(dismiss).Children(func() {
		icon("close", 14, colTextMuted)
	})
}

func dialogWithClose(open *ui.Signal[bool], content func(ui.Element)) {
	ui.Dialog(open, func(panel ui.Element) {
		content(panel)
		dialogCloseButton(func() { open.Set(false) })
	})
}

func dialogForWithClose[T comparable](item *ui.Signal[T], content func(T, ui.Element)) {
	ui.DialogFor(item, func(value T, panel ui.Element) {
		content(value, panel)
		dialogCloseButton(func() { var zero T; item.Set(zero) })
	})
}

// moduleActions 将操作放在所属内容区内，不额外绘制弹窗底栏。
func moduleActions(actions func()) {
	if actions != nil {
		ui.Row().Style(moduleActionsSt).Children(actions)
	}
}

// 表单操作固定在滚动区外，内容较长时仍可取消或提交。
func formFooter(actions func()) {
	if actions == nil {
		return
	}
	ui.Row().Style(s.Of(moduleActionsSt, s.Padding(12, 20), s.Background(colSidebar),
		dialogFooterDivider)).Children(actions)
}
