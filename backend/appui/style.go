package appui

import (
	"fmt"

	"github.com/egoist/mygo/style"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 与参考项目 global.css / theme.css 完全一致的颜色令牌（亮色 / 暗色）。
var (
	colBG           = s.LightDark(s.Hex("#eef1f6"), s.Hex("#09090b"))
	colSurface      = s.LightDark(s.Hex("#ffffff"), s.Hex("#18181b"))
	colElevated     = s.LightDark(s.Hex("#ffffff"), s.Hex("#27272a"))
	colSidebar      = s.LightDark(s.Hex("#f8fafc"), s.Hex("#141416"))
	colSidebarHover = s.LightDark(s.Hex("#f1f5f9"), s.Hex("#3f3f46"))
	colHeader       = s.LightDark(s.Hex("#ffffff"), s.Hex("#18181b"))
	colMuted        = s.LightDark(s.Hex("#f1f5f9"), s.Hex("#27272a"))
	colCodeBG       = s.LightDark(s.Hex("#f1f5f9"), s.Hex("#27272a"))
	colStripe       = s.LightDark(s.Hex("#fafbfc"), s.Hex("#1c1c1f"))
	colTableHover   = s.LightDark(s.Hex("#f1f5f9"), s.Hex("#27272a"))
	colPanelGradEnd = s.LightDark(s.Hex("#f8fafc"), s.Hex("#1c1c1f"))

	colAccent      = s.LightDark(s.Hex("#22c55e"), s.Hex("#34d399"))
	colAccentHover = s.LightDark(s.Hex("#16a34a"), s.Hex("#6ee7b7"))
	colAccentSoft  = s.LightDark(s.RGBA(34, 197, 94, 0.12), s.RGBA(52, 211, 153, 0.14))
	colAccentWhite = s.Hex("#ffffff")

	colText       = s.LightDark(s.Hex("#1e293b"), s.Hex("#fafafa"))
	colTextMuted  = s.LightDark(s.Hex("#64748b"), s.Hex("#a1a1aa"))
	colBorder     = s.LightDark(s.Hex("#e2e8f0"), s.RGBA(255, 255, 255, 0.1))
	colTermBorder = s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.1))

	colInfoSoft   = s.LightDark(s.RGBA(59, 130, 246, 0.12), s.RGBA(96, 165, 250, 0.14))
	colInfoBorder = s.LightDark(s.RGBA(59, 130, 246, 0.28), s.RGBA(96, 165, 250, 0.3))
	colInfoText   = s.LightDark(s.Hex("#1d4ed8"), s.Hex("#93c5fd"))
	colInfoHover  = s.LightDark(s.Hex("#eff6ff"), s.RGBA(59, 130, 246, 0.18))

	colDangerText  = s.LightDark(s.Hex("#dc2626"), s.Hex("#fca5a5"))
	colDangerSoft  = s.LightDark(s.Hex("#fef2f2"), s.RGBA(248, 113, 113, 0.14))
	colDangerHover = s.LightDark(s.Hex("#fef2f2"), s.RGBA(248, 113, 113, 0.18))
	colWarningSoft = s.LightDark(s.Hex("#fffbeb"), s.RGBA(251, 191, 36, 0.12))
	colWarningText = s.LightDark(s.Hex("#d97706"), s.Hex("#fcd34d"))
	colPurpleSoft  = s.LightDark(s.Hex("#f5f3ff"), s.RGBA(167, 139, 250, 0.14))
	colPurpleText  = s.LightDark(s.Hex("#7c3aed"), s.Hex("#c4b5fd"))

	colTermScreenBG  = s.LightDark(s.Hex("#f4f6f9"), s.Hex("#1a1a20"))
	colTermScreenBrd = s.LightDark(s.RGBA(34, 197, 94, 0.28), s.RGBA(52, 211, 153, 0.28))
	colTerminalPane  = s.LightDark(s.Hex("#eef1f6"), s.Hex("#0c0c0e"))
	colDropOverlay   = s.LightDark(s.RGBA(255, 255, 255, 0.92), s.RGBA(9, 9, 11, 0.88))
	colShadow        = s.LightDark(s.RGBA(15, 23, 42, 0.06), s.RGBA(0, 0, 0, 0.45))
	colShadowLG      = s.LightDark(s.RGBA(15, 23, 42, 0.12), s.RGBA(0, 0, 0, 0.55))
	colStatusOK      = s.Hex("#50a14f")
	colStatusWarn    = s.Hex("#c18401")
	colStatusErr     = s.Hex("#e45649")
	colOverlaySubtle = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.08))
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

	dialogSt = s.Of(s.Width(720), s.Padding(0), s.Gap(0), s.Radius(12), s.Overflow(s.Clip),
		s.Background(colSurface), s.BorderWidth(1), s.BorderColor(colBorder))
	dialogHeaderSt = s.Of(s.Width(s.Fill), s.Height(56), s.Padding(16, 20), s.Gap(8),
		s.Align(s.Center), s.Justify(s.SpaceBetween), s.Background(colSidebar),
		s.BorderWidth(0, 0, 1, 0), s.BorderColor(colBorder))
	dialogBodySt = s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Padding(20), s.Gap(12),
		s.Overflow(s.Scroll))
	dialogFooterSt = s.Of(s.Width(s.Fill), s.Padding(12, 20), s.Gap(10), s.Align(s.Center),
		s.Justify(s.End), s.Background(colSidebar), s.BorderWidth(1, 0, 0, 0), s.BorderColor(colBorder))
	dialogToolbarSt = s.Of(s.Width(s.Fill), s.Padding(10, 12), s.Gap(10), s.Align(s.Center),
		s.Radius(8), s.Background(colSidebar), s.BorderWidth(1), s.BorderColor(colBorder))
)

// applyTheme 按参考项目偏好（light / dark）配置 MyGo 主题；所有控件由 GPU 绘制。
func applyTheme(c *ui.Context, appTheme string) {
	light, dark := ui.LightTheme(), ui.DarkTheme()
	for _, t := range []*ui.Theme{light, dark} {
		t.Background = colBG
		t.Surface = colSurface
		t.SurfaceHover = colTableHover
		t.SurfacePressed = colSidebarHover
		t.Border = colBorder
		t.Text = colText
		t.TextMuted = colTextMuted
		t.Accent = colAccent
		t.AccentHover = colAccentHover
		t.AccentPressed = colAccentHover
		t.AccentText = colAccentWhite
		t.Selection = colAccentSoft
		t.Focus = colAccentHover
		t.Success = colAccent
		t.Warning = colWarningText
		t.Danger = colDangerText
		t.Font = "Microsoft YaHei, Segoe UI, system-ui, sans-serif"
		t.FontSize = 13
		t.Radius = 7
		t.Spacing = 4
		t.FocusRingWidth = 2
		t.FocusRingOffset = 1
	}
	ansiDark = appTheme == "dark"
	if appTheme == "dark" {
		c.SetTheme(dark)
	} else {
		c.SetTheme(light)
	}
}

// tabButton 参考 AppTabBar：未选中透明；选中为绿色实心、白字、圆角 7。
func tabButton(selected *ui.Signal[string], id, title string, closable bool, iconSVG string, onSelect, onClose func()) ui.Element {
	isActive := func() bool { return selected.Get() == id }
	return ui.Row().Style(s.Of(s.Height(30), s.Padding(0, 10), s.Gap(6), s.Radius(7),
		s.BorderWidth(1), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Shrink(0),
		s.Dynamic(func() s.Attr {
			if isActive() {
				return s.Of(s.Background(colAccent), s.BorderColor(colAccent))
			}
			return s.Of(s.Background(s.Transparent), s.BorderColor(s.Transparent))
		}))).OnClick(onSelect).Children(func() {
		if iconSVG != "" {
			ui.Icon(svgByName(iconSVG)).Style(s.Of(s.Width(14), s.Height(14), s.FontSize(14),
				s.Dynamic(func() s.Attr {
					if isActive() {
						return s.TextColor(colAccentWhite)
					}
					return s.TextColor(colTextMuted)
				})))
		}
		ui.Text(title).Style(s.Of(s.FontSize(13), s.SingleLine(true), s.MaxWidth(160), s.NoWrap(true),
			s.Dynamic(func() s.Attr {
				if isActive() {
					return s.Of(s.FontWeight(s.Semibold), s.TextColor(colAccentWhite))
				}
				return s.TextColor(colTextMuted)
			})))
		if closable {
			ui.Box().Style(s.Of(s.Width(16), s.Height(16), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
				s.Cursor(s.CursorPointer), s.Dynamic(func() s.Attr {
					if isActive() {
						return s.Background(colAccentWhite.Alpha(0.2))
					}
					return s.Background(s.Transparent)
				}))).OnClick(onClose).Children(func() {
				ui.Text("×").Style(s.Of(s.FontSize(12), s.Dynamic(func() s.Attr {
					if isActive() {
						return s.TextColor(colAccentWhite)
					}
					return s.TextColor(colTextMuted)
				})))
			})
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
	return ui.Button(label).Style(s.Of(s.Padding(0, 12), s.MinHeight(28), s.FontSize(12), s.Radius(7),
		s.Background(colElevated), s.BorderWidth(1), s.BorderColor(colTermBorder),
		s.Cursor(s.CursorPointer))).OnClick(onClick)
}

// coloredToolButton 参考彩色文字按钮（.term-btn--xxx / .btn-connect / .btn-edit）。
func coloredToolButton(label string, fg, bg, border style.Color, onClick func()) ui.Element {
	return ui.Button(label).Style(s.Of(s.Padding(0, 12), s.MinHeight(28), s.FontSize(12), s.Radius(7),
		s.Background(bg), s.TextColor(fg), s.BorderWidth(1), s.BorderColor(border),
		s.Cursor(s.CursorPointer))).OnClick(onClick)
}

// primaryToolButton 主色按钮（#22c55e 实心白字）。
func primaryToolButton(label string, onClick func()) ui.Element {
	return ui.PrimaryButton(label).Style(s.Of(s.Padding(0, 14), s.MinHeight(32), s.FontSize(13),
		s.Radius(7), s.Background(colAccent), s.TextColor(colAccentWhite),
		s.Cursor(s.CursorPointer))).OnClick(onClick)
}

// headerGhostButton 页头幽灵按钮（参考 .header-btn-ghost）：32 高、透明底+边框。
func headerGhostButton(label string, onClick func()) ui.Element {
	return ui.Button(label).Style(s.Of(s.Height(32), s.MinHeight(32), s.Padding(0, 14), s.FontSize(13), s.Radius(7),
		s.Background(colBG), s.BorderWidth(1), s.BorderColor(colBorder),
		s.Cursor(s.CursorPointer))).OnClick(onClick)
}

// field 表单标签 + 输入框。
func field(label string, value *ui.Signal[string], placeholder string) {
	ui.Column().Style(s.Of(s.Gap(4), s.Grow(1), s.MinWidth(140))).Children(func() {
		ui.Text(label).Style(labelSt)
		ui.TextInput(value).Placeholder(placeholder).Style(inputSt)
	})
}

// modalDialog 参考项目统一弹窗：头部 sidebar、内容滚动、底部 sidebar 操作栏。
func modalDialog(open *ui.Signal[bool], title string, width float32, body func(), footer func()) {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(s.Of(dialogSt, s.Width(width)))
		ui.Row().Style(dialogHeaderSt).Children(func() {
			ui.Text(title).Style(titleSt)
			ui.Text("×").Style(s.Of(s.FontSize(18), s.TextColor(colTextMuted), s.Cursor(s.CursorPointer))).
				OnClick(func() { open.Set(false) })
		})
		ui.Column().Style(dialogBodySt).Children(body)
		if footer != nil {
			ui.Row().Style(dialogFooterSt).Children(footer)
		}
	})
}

// dialogs90 参考项目大弹窗：约占窗口 90% 宽、88% 高。
func dialogs90(open *ui.Signal[bool], title string, body func(), footer func()) {
	ui.Dialog(open, func(panel ui.Element) {
		panel.Style(s.Of(dialogSt, s.Width(s.Percent(90)), s.Height(s.Percent(88)), s.MaxWidth(1400)))
		ui.Row().Style(dialogHeaderSt).Children(func() {
			ui.Text(title).Style(titleSt)
			ui.Text("×").Style(s.Of(s.FontSize(18), s.TextColor(colTextMuted), s.Cursor(s.CursorPointer))).
				OnClick(func() { open.Set(false) })
		})
		ui.Column().Style(s.Of(dialogBodySt, s.Padding(16, 20), s.Gap(12))).Children(body)
		if footer != nil {
			ui.Row().Style(dialogFooterSt).Children(footer)
		}
	})
}

// confirmDialog 确认对话框（参考 ElMessageBox）。
func confirmDialog(open *ui.Signal[bool], title, message, okLabel string, onOK func()) {
	ui.AlertDialog(open, title, message,
		ui.AlertButton{Label: "取消"},
		ui.AlertButton{Label: okLabel, OnClick: onOK})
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
