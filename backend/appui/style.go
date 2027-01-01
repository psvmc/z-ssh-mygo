package appui

import (
	"fmt"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 暗色主题统一使用石板灰与低饱和青绿，原生控件、终端和设置预览共用。
var (
	nightSidebar     = s.Hex("#20262e")
	nightHover       = s.Hex("#38434e")
	nightBG          = s.Hex("#1b2027")
	nightPanel       = s.Hex("#252c34")
	nightField       = s.Hex("#303943")
	nightPressed     = s.Hex("#404c59")
	nightText        = s.Hex("#d3d9df")
	nightMuted       = s.Hex("#afbccb")
	nightAccent      = s.Hex("#73bdab")
	nightAccentHover = s.Hex("#91cfbc")
	nightOnAccent    = s.Hex("#102d27")
	nightWarning     = s.Hex("#e4bd83")
	nightDanger      = s.Hex("#efa19c")
	nightInfo        = s.Hex("#9bbfe2")
	nightTerminal    = s.Hex("#1e242b")
)

// 亮色与暗色语义色。
var (
	colBG           = s.LightDark(s.Hex("#f1f4f8"), nightBG)
	colSurface      = s.LightDark(s.Hex("#ffffff"), nightPanel)
	colElevated     = s.LightDark(s.Hex("#ffffff"), nightField)
	colSidebar      = s.LightDark(s.Hex("#f8fafc"), nightSidebar)
	colSidebarHover = s.LightDark(s.Hex("#f1f5f9"), nightPressed)
	colHeader       = s.LightDark(s.Hex("#ffffff"), nightPanel)
	colMuted        = s.LightDark(s.Hex("#f1f5f9"), nightField)
	colCodeBG       = s.LightDark(s.Hex("#f1f5f9"), nightField)
	colStripe       = s.LightDark(s.Hex("#fafbfc"), s.Hex("#283039"))
	colTableHover   = s.LightDark(s.Hex("#f3f9f6"), nightField)
	colPanelGradEnd = s.LightDark(s.Hex("#f8fafc"), s.Hex("#283039"))

	colAccent      = s.LightDark(s.Hex("#158441"), nightAccent)
	colAccentHover = s.LightDark(s.Hex("#126e3b"), nightAccentHover)
	colAccentSoft  = s.LightDark(s.RGBA(22, 163, 74, 0.10), nightAccent.Alpha(0.14))
	// colAccentWhite 为落在主色实心背景上的前景色：暗色主色偏亮，改用深色字保证对比度。
	colAccentWhite = s.LightDark(s.Hex("#ffffff"), nightOnAccent)

	// 表单控件（输入框、搜索框、下拉框）在暗色下用更浅一档的面板色，避免与弹窗底色融为一体。
	colField       = s.LightDark(s.Hex("#ffffff"), nightField)
	colFieldHover  = s.LightDark(s.Hex("#f8fafc"), nightHover)
	colFieldBorder = s.LightDark(s.RGBA(15, 23, 42, 0.1), s.RGBA(204, 219, 231, 0.1))

	colDangerSolid = s.LightDark(s.Hex("#dc2626"), s.Hex("#b91c1c"))

	colText      = s.LightDark(s.Hex("#1e293b"), nightText)
	colTextMuted = s.LightDark(s.Hex("#596c82"), nightMuted)
	// 边线统一使用更淡的描边色，视觉上更细、更轻；MyGo 的边框绘制最小为 1 物理像素，无法再窄。
	colBorder     = s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(204, 219, 231, 0.12))
	colTermBorder = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(204, 219, 231, 0.12))

	colInfoSoft   = s.LightDark(s.RGBA(59, 130, 246, 0.12), s.RGBA(143, 183, 220, 0.14))
	colInfoBorder = s.LightDark(s.RGBA(59, 130, 246, 0.28), s.RGBA(143, 183, 220, 0.3))
	colInfoText   = s.LightDark(s.Hex("#1d4ed8"), nightInfo)
	colInfoHover  = s.LightDark(s.Hex("#eff6ff"), nightInfo.Alpha(.18))

	colDangerText  = s.LightDark(s.Hex("#dc2626"), nightDanger)
	colDangerSoft  = s.LightDark(s.Hex("#fef2f2"), s.RGBA(231, 143, 137, 0.14))
	colDangerHover = s.LightDark(s.Hex("#fef2f2"), s.RGBA(231, 143, 137, 0.18))
	colWarningSoft = s.LightDark(s.Hex("#fffbeb"), s.RGBA(221, 177, 114, 0.12))
	colWarningText = s.LightDark(s.Hex("#d97706"), nightWarning)
	colPurpleSoft  = s.LightDark(s.Hex("#f5f3ff"), s.RGBA(179, 157, 220, 0.14))
	colPurpleText  = s.LightDark(s.Hex("#7c3aed"), s.Hex("#bcaedf"))

	colTermScreenBG  = s.LightDark(s.Hex("#f4f6f9"), nightTerminal)
	colTermScreenBrd = s.LightDark(s.RGBA(34, 197, 94, 0.28), nightAccent.Alpha(0.28))
	colTerminalPane  = s.LightDark(s.Hex("#f1f4f8"), nightBG)
	colDropOverlay   = s.LightDark(s.RGBA(255, 255, 255, 0.92), s.RGBA(27, 32, 39, 0.88))
	colShadow        = s.LightDark(s.RGBA(15, 23, 42, 0.06), s.RGBA(7, 12, 18, 0.32))
	colShadowLG      = s.LightDark(s.RGBA(15, 23, 42, 0.12), s.RGBA(7, 12, 18, 0.44))
	// 终端连接状态点：暗色背景上提亮，保证可辨识。
	colStatusOK      = s.LightDark(s.Hex("#50a14f"), s.Hex("#84c5a3"))
	colStatusWarn    = s.LightDark(s.Hex("#c18401"), s.Hex("#e1b578"))
	colStatusErr     = s.LightDark(s.Hex("#e45649"), s.Hex("#e58d8a"))
	colOverlaySubtle = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(204, 219, 231, 0.08))
)

// 兼容别名。
var (
	cAccent   = colAccent
	cAccentTx = colAccentWhite
	cInfo     = colInfoText
	cWarning  = colWarningText
	cDanger   = colDangerText
	cPurple   = colPurpleText
	cSuccess  = colAccent
)

// 参考项目的布局样式。
var (
	fullSize = s.Of(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.MinHeight(0))
	rootCol  = s.Of(fullSize, s.Gap(0), s.Background(colBG))

	titleBarSt = s.Of(s.Width(s.Fill), s.Height(34), s.Padding(0, 0, 0, 12), s.Gap(12),
		s.Align(s.Center), s.Background(colHeader), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))

	tabBarSt = s.Of(s.Width(s.Fill), s.Padding(6, 10), s.Gap(4), s.Align(s.Center),
		s.Background(colSidebar), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))

	toolbarSt = s.Of(s.Width(s.Fill), s.Height(48), s.Padding(0, 16), s.Gap(12), s.Align(s.Center),
		s.Background(colHeader), s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))

	panelSt = s.Of(fullSize, s.Gap(0), s.Background(colBG))

	cardPanelSt = s.Of(fullSize, s.Radius(10), s.Overflow(s.Clip),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: colShadow}))

	sectionSt = s.Of(s.Padding(14), s.Gap(12), s.Radius(12),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))

	cardSt = s.Of(s.Padding(12), s.Gap(8), s.Radius(10),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))

	labelSt  = s.Of(s.FontSize(12), s.TextColor(colTextMuted))
	titleSt  = s.Of(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(colText))
	h2St     = s.Of(s.FontSize(18), s.FontWeight(s.Semibold), s.TextColor(colText))
	subtleSt = s.Of(s.FontSize(12), s.TextColor(colTextMuted))
	bodySt   = s.Of(s.FontSize(13), s.TextColor(colText))
	inputSt  = s.Of(s.Width(s.Fill), s.MinWidth(0))

	colDialogDivider    = s.LightDark(s.RGBA(15, 23, 42, .06), s.RGBA(204, 219, 231, .085))
	dialogHeaderDivider = s.Of(s.BorderWidth(0, 0, .5, 0), s.BorderColor(colDialogDivider))
	dialogFooterDivider = s.Of(s.BorderWidth(.5, 0, 0, 0), s.BorderColor(colDialogDivider))

	dialogSt = s.Of(s.Width(720), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))
	dialogHeaderSt = s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 52, 16, 20), s.Gap(8),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Background(colSidebar),
		dialogHeaderDivider)
	dialogBodySt = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(20), s.Gap(12),
		s.Overflow(s.Scroll))
	moduleActionsSt = s.Of(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Justify(s.End), s.Shrink(0))
	dialogToolbarSt = s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Align(s.Center),
		s.Radius(8), s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder))
)

// applyTheme 按参考项目偏好（light / dark）配置 MyGo 主题；所有控件由 GPU 绘制。
// 亮暗两套主题的控件表面色分别设置：暗色下输入框与默认按钮使用比弹窗底色更浅的面板色，
// 主色上的文字用深色保证对比度。
func applyTheme(c *ui.Context, appTheme string) {
	light, dark := ui.LightTheme(), ui.DarkTheme()
	for _, t := range []*ui.Theme{light, dark} {
		t.Font = "Microsoft YaHei, Segoe UI, system-ui, sans-serif"
		t.FontSize = 13
		t.Radius = 7
		t.Spacing = 4
		t.FocusRingWidth = 2
		t.FocusRingOffset = 1
	}
	// 亮色
	light.Dark = false
	light.Background = s.Hex("#f1f4f8")
	light.Surface = s.Hex("#ffffff")
	light.SurfaceHover = s.Hex("#f1f5f9")
	light.SurfacePressed = s.Hex("#e2e8f0")
	light.Border = s.RGBA(15, 23, 42, 0.09)
	light.BorderStrong = s.RGBA(15, 23, 42, 0.18)
	light.Text = s.Hex("#1e293b")
	light.TextMuted = s.Hex("#596c82")
	light.Accent = s.Hex("#158441")
	light.AccentHover = s.Hex("#126e3b")
	light.AccentPressed = s.Hex("#126e3b")
	light.AccentText = s.Hex("#ffffff")
	light.Selection = s.RGBA(34, 197, 94, 0.25)
	light.Focus = s.RGBA(34, 197, 94, 0.55)
	light.Success = s.Hex("#158441")
	light.Warning = s.Hex("#d97706")
	light.Danger = s.Hex("#dc2626")
	light.Scrollbar = s.RGBA(0, 0, 0, 0.3)
	light.Inverse = s.Hex("#1e293b")
	light.InverseText = s.Hex("#ffffff")
	// 暗色
	dark.Dark = true
	dark.Background = nightBG
	dark.Surface = nightField
	dark.SurfaceHover = nightHover
	dark.SurfacePressed = nightPressed
	dark.Border = s.RGBA(204, 219, 231, 0.09)
	dark.BorderStrong = s.RGBA(204, 219, 231, 0.18)
	dark.Text = nightText
	dark.TextMuted = nightMuted
	dark.Accent = nightAccent
	dark.AccentHover = nightAccentHover
	dark.AccentPressed = s.Hex("#64aa99")
	dark.AccentText = nightOnAccent
	dark.Selection = nightAccent.Alpha(0.28)
	dark.Focus = nightAccent.Alpha(0.6)
	dark.Success = nightAccent
	dark.Warning = nightWarning
	dark.Danger = nightDanger
	dark.Scrollbar = s.RGBA(204, 219, 231, 0.28)
	dark.Inverse = s.Hex("#c6d0d9")
	dark.InverseText = nightPanel
	ansiDark = appTheme == "dark"
	if appTheme == "dark" {
		c.SetTheme(dark)
	} else {
		c.SetTheme(light)
	}
}

// 选中标签使用浅色底和主题色描边。
func tabButton(selected *ui.Signal[string], id, title string, closable bool, iconSVG string, onSelect, onClose func()) ui.Element {
	isActive := func() bool { return selected.Get() == id }
	return ui.Row().Style(s.Of(s.Height(30), s.Padding(0, 10), s.Gap(6), s.Radius(7),
		s.BorderWidth(1), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Shrink(0),
		s.Dynamic(func() s.Attr {
			if isActive() {
				return s.Of(s.Background(colAccentSoft), s.BorderColor(buttonColors[btnSuccess].border))
			}
			return s.Of(s.Background(s.Transparent), s.BorderColor(s.Transparent), s.Hover(s.Background(colMuted)))
		}))).OnClick(onSelect).Children(func() {
		if iconSVG != "" {
			ui.Icon(svgByName(iconSVG)).Style(s.Of(s.Width(14), s.Height(14), s.FontSize(14),
				s.Dynamic(func() s.Attr {
					if isActive() {
						return s.TextColor(colAccentHover)
					}
					return s.TextColor(colTextMuted)
				})))
		}
		tabTitle := func() {
			ui.Text(title).Tooltip(title).Style(s.Of(s.FontSize(13), s.SingleLine(true), s.MaxWidth(160), s.MinWidth(0),
				s.Dynamic(func() s.Attr {
					if isActive() {
						return s.Of(s.FontWeight(s.Semibold), s.TextColor(colAccentHover))
					}
					return s.TextColor(colTextMuted)
				})))
		}
		if closable {
			ui.Row().Style(s.Of(s.Gap(4), s.Align(s.Center), s.MinWidth(0))).Children(func() {
				tabTitle()
				ui.Box().Label("关闭 " + title).Tooltip("关闭").Style(s.Of(s.Width(16), s.Height(16), s.Shrink(0), s.Align(s.Center), s.Justify(s.Center), s.Radius(4), s.Cursor(s.CursorPointer), s.Hover(s.Background(colDangerSoft)), s.Pressed(s.Background(colDangerHover)))).OnClick(onClose).Children(func() {
					ui.Icon(iconCloseSVG).Style(s.Of(s.Width(13), s.Height(13), s.FontSize(13), s.TextColor(colDangerText)))
				})
			})
		} else {
			tabTitle()
		}
	})
}

// wrapIcon 把 SVG 包装为字符串供图标标签数据使用。
func wrapIcon(svg *ui.SVG) string { return svgName(svg) }

var svgNames = map[*ui.SVG]string{
	iconMonitorSVG:      "monitor",
	iconConnectionSVG:   "connection",
	iconCloseSVG:        "close",
	iconMinusSVG:        "minus",
	iconMaximizeSVG:     "maximize",
	iconRestoreSVG:      "restore",
	iconSearchSVG:       "search",
	iconMoreSVG:         "more",
	iconPlusSVG:         "plus",
	iconFolderSVG:       "folder",
	iconFolderOpenSVG:   "folder-open",
	iconFolderAddSVG:    "folder-add",
	iconEditSVG:         "edit",
	iconDeleteSVG:       "delete",
	iconCopySVG:         "copy",
	iconRefreshSVG:      "refresh",
	iconDownloadSVG:     "download",
	iconUploadSVG:       "upload",
	iconGridSVG:         "grid",
	iconOperationSVG:    "operation",
	iconDataAnalysisSVG: "data-analysis",
	iconTrendSVG:        "trend",
	iconBackSVG:         "back",
	iconLinkSVG:         "link",
	iconDocumentSVG:     "document",
	iconDocumentAddSVG:  "document-add",
	iconKeySVG:          "key",
	iconWarningSVG:      "warning",
	iconLockSVG:         "lock",
	iconClockSVG:        "clock",
	iconSwitchSVG:       "switch",
	iconPlatformSVG:     "platform",
	iconCpuSVG:          "cpu",
	iconCoinSVG:         "coin",
	iconUserSVG:         "user",
	iconListSVG:         "list",
	iconSettingSVG:      "setting",
	iconInfoSVG:         "info",
	iconBoxSVG:          "box",
	iconTimerSVG:        "timer",
	iconNotebookSVG:     "notebook",
	iconMagicSVG:        "magic",
	iconToolsSVG:        "tools",
	iconChevronDownSVG:  "chevron-down",
	iconRankSVG:         "rank",
	iconCheckSVG:        "check",
}

func svgByName(name string) *ui.SVG {
	for svg, n := range svgNames {
		if n == name {
			return svg
		}
	}
	return iconMonitorSVG
}

func svgName(svg *ui.SVG) string {
	if n, ok := svgNames[svg]; ok {
		return n
	}
	return ""
}

// icon 渲染一个线性 SVG 图标（颜色继承文本色）。
func icon(name string, size float32, color style.Color) ui.Element {
	return ui.Icon(svgByName(name)).Style(s.Of(s.Width(size), s.Height(size), s.FontSize(size), s.TextColor(color)))
}

// iconButton 标题栏控制按钮：44×34 透明、图标 12px。
func iconButton(iconName string, width float32, tip string, onClick func()) ui.Element {
	return ui.Box().Style(s.Of(s.Width(width), s.Height(34), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), s.Background(s.Transparent))).Tooltip(tip).OnClick(onClick).Children(func() {
		icon(iconName, 13, colTextMuted)
	})
}

// iconButtonPopup 最大化/还原双图标按钮。
func iconButtonPopup(maxName, restoreName string, maximized *ui.Signal[bool], tip string, onClick func()) ui.Element {
	return ui.Box().Style(s.Of(s.Width(44), s.Height(34), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), s.Background(s.Transparent))).Tooltip(tip).OnClick(onClick).Children(func() {
		ui.Icon(func() *ui.SVG {
			if maximized.Get() {
				return svgByName(restoreName)
			}
			return svgByName(maxName)
		}).Style(s.Of(s.Width(13), s.Height(13), s.FontSize(13), s.TextColor(colTextMuted)))
	})
}

// closeButton 关闭按钮：hover 红色底白色图标。
func closeButton(onClick func()) ui.Element {
	return ui.Box().Style(s.Of(s.Width(44), s.Height(34), s.Align(s.Center), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), s.Background(s.Transparent))).Tooltip("关闭").OnClick(onClick).Children(func() {
		icon("close", 13, colTextMuted)
	})
}

// toolButton 参考小按钮：白底、1px 边框、圆角 7、12px。
func toolButton(label string, onClick func()) ui.Element {
	return actionButton(label, btnDefault, btnToolbar, onClick)
}

// primaryToolButton 主色按钮（#158441 实心白字）。
func primaryToolButton(label string, onClick func()) ui.Element {
	return actionButton(label, btnPrimary, btnRegular, onClick)
}

// headerGhostButton 页头次要操作。
func headerGhostButton(label string, onClick func()) ui.Element {
	return actionButton(label, btnDefault, btnRegular, onClick)
}

// field 表单标签 + 输入框。
func field(label string, value *ui.Signal[string], placeholder string) {
	ui.Column().Style(s.Of(s.Gap(4), s.Grow(1), s.MinWidth(140))).Children(func() {
		ui.Text(label).Style(labelSt)
		ui.TextInput(value).Placeholder(placeholder).Style(inputSt)
	})
}

func compactPanelStyle(width float32) s.Attr {
	return s.Of(dialogSt, s.Width(width), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(92)))
}

// modalDialog 参考项目统一弹窗：操作跟随表单内容。
func modalDialog(open *ui.Signal[bool], title string, width float32, body func(), actions func()) {
	dialogWithClose(open, func(panel ui.Element) {
		panel.Style(compactPanelStyle(width))
		ui.Row().Style(dialogHeaderSt).Children(func() {
			ui.Text(title).Style(titleSt)
		})
		ui.Column().Style(dialogBodySt).Children(body)
		formFooter(actions)
	})
}

// dialogs90 参考项目大弹窗：约占窗口 90% 宽、88% 高。
func dialogs90(open *ui.Signal[bool], title string, body func(), actions func()) {
	dialogWithClose(open, func(panel ui.Element) {
		panel.Style(s.Of(dialogSt, s.Width(s.Percent(90)), s.Height(s.Percent(88)), s.MaxWidth(1400)))
		ui.Row().Style(dialogHeaderSt).Children(func() {
			ui.Text(title).Style(titleSt)
		})
		ui.Column().Style(s.Of(dialogBodySt, s.Padding(16, 20), s.Gap(12))).Children(func() {
			body()
			moduleActions(actions)
		})
	})
}

// confirmDialog 确认对话框（参考 ElMessageBox）。
func confirmDialog(open *ui.Signal[bool], title, message, okLabel string, onOK func()) {
	confirmDialogWithGlyph(nil, btnDefault, open, title, message, okLabel, onOK)
}

// confirmDialogWithGlyph 带入口按钮同款图标的确认对话框。
func confirmDialogWithGlyph(glyph *ui.SVG, kind buttonKind, open *ui.Signal[bool], title, message, okLabel string, onOK func()) {
	dialogWithClose(open, func(panel ui.Element) {
		panel.Role(ui.RoleAlertDialog).Label(title).Style(s.Of(dialogSt, s.Width(420), s.MaxWidth(s.Percent(96)), s.MaxHeight(s.Percent(90))))
		if glyph != nil {
			ui.Row().Style(dialogHeaderSt, s.Justify(s.Start), s.Gap(10)).Children(func() {
				dialogHeaderIcon(glyph, kind)
				ui.Text(title).Style(s.Of(titleSt, s.SingleLine(true))).Tooltip(title)
			})
		} else {
			ui.Row().Style(dialogHeaderSt).Children(func() {
				ui.Text(title).Style(s.Of(titleSt, s.SingleLine(true))).Tooltip(title)
			})
		}
		ui.Column().Style(dialogBodySt).Children(func() {
			ui.Text(message).Style(s.Of(s.Width(s.Fill), s.TextColor(colText)))
		})
		formFooter(func() {
			dlgDefaultButton("取消", func() { open.Set(false) })
			dlgPrimaryButton(okLabel, func() {
				open.Set(false)
				if onOK != nil {
					onOK()
				}
			}).AutoFocus()
		})
	})
}

// toastError 在窗口内显示错误提示。
func toastError(err error) {
	if err == nil {
		return
	}
	if c := ui.Current(); c != nil {
		c.Toast(err.Error())
	}
}

func toast(msg string) {
	if c := ui.Current(); c != nil {
		c.Toast(msg)
	}
}

// joinNonEmpty 拼接非空字符串。
func joinNonEmpty(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return fmt.Sprint(out)
}

// paletteOf 根据状态返回语义颜色。
func paletteOf(status string) style.Color {
	switch status {
	case "success", "online", "up", "active", "running", "true", "connected":
		return colAccent
	case "failed", "offline", "down", "error", "dead", "locked", "disconnected":
		return colDangerText
	case "warning", "partial", "stopped", "suspended", "connecting", "reconnecting":
		return colWarningText
	default:
		return colTextMuted
	}
}

// divider 参考 --app-border 的 1px 分割线。
func divider() ui.Element {
	return ui.Divider().Style(s.Background(colBorder))
}
