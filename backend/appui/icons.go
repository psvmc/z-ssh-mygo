package appui

import "github.com/egoist/mygo/ui"

// Element Plus 风格的 24×24 线性图标，由 MyGo 的 SVG 渲染器在 GPU 上绘制。
const svgOpen = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">`
const svgClose = `</svg>`

func parseIcon(body string) *ui.SVG {
	return ui.MustParseSVG([]byte(svgOpen + body + svgClose))
}

var (
	iconEyeSVG     = parseIcon(`<path d="M2 12s3.6-7 10-7 10 7 10 7-3.6 7-10 7S2 12 2 12Z"/><circle cx="12" cy="12" r="3"/>`)
	iconEyeOffSVG  = parseIcon(`<path d="M3 3l18 18M9 5.5Q10.5 5 12 5c6.4 0 10 7 10 7s-1 2-3 3.8M6 7C3.4 9 2 12 2 12s3.6 7 10 7q2 0 4-1M9.9 9.9a3 3 0 0 0 4.2 4.2"/>`)
	iconMonitorSVG = parseIcon(`<rect x="2.5" y="4" width="19" height="13" rx="2"/><path d="M8 21h8M12 17v4"/>`)

	iconConnectionSVG = parseIcon(`<circle cx="6" cy="6" r="2.5"/><circle cx="18" cy="18" r="2.5"/><circle cx="6" cy="18" r="2.5"/><circle cx="18" cy="6" r="2.5"/><path d="M8 8l8 8M16 8l-8 8"/>`)

	iconCloseSVG = parseIcon(`<path d="M6 6l12 12M18 6L6 18"/>`)

	iconMinusSVG = parseIcon(`<path d="M5 12h14"/>`)

	iconMaximizeSVG = parseIcon(`<rect x="4.5" y="4.5" width="15" height="15" rx="1"/>`)

	iconRestoreSVG = parseIcon(`<rect x="4" y="8" width="12" height="12" rx="1"/><path d="M8 8V4h12v12h-4"/>`)

	iconSearchSVG = parseIcon(`<circle cx="11" cy="11" r="6.5"/><path d="M20 20l-4.2-4.2"/>`)

	iconMoreSVG = parseIcon(`<circle cx="5" cy="12" r="1.5"/><circle cx="12" cy="12" r="1.5"/><circle cx="19" cy="12" r="1.5"/>`)

	iconPlusSVG = parseIcon(`<path d="M12 5v14M5 12h14"/>`)

	iconFolderSVG = parseIcon(`<path d="M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2V7z"/>`)

	iconFolderOpenSVG = parseIcon(`<path d="M3 7a2 2 0 012-2h4l2 2h7a2 2 0 012 2v1H5.2a2 2 0 00-1.9 1.4L3 18.5"/><path d="M3 18.5L5.2 11h15.4l-1.9 6.6a2 2 0 01-1.9 1.4H4.6A2 2 0 013 18.5z"/>`)

	iconFolderAddSVG = parseIcon(`<path d="M3 7a2 2 0 012-2h4l2 2h8a2 2 0 012 2v8a2 2 0 01-2 2H5a2 2 0 01-2-2V7z"/><path d="M12 10v6M9 13h6"/>`)

	iconEditSVG = parseIcon(`<path d="M4 20h4l10-10-4-4L4 16v4z"/><path d="M13.5 6.5l4 4"/>`)

	iconDeleteSVG = parseIcon(`<path d="M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13"/><path d="M10 11v6M14 11v6"/>`)

	iconEraserSVG = parseIcon(`<path d="M5 14.5L14 5.5a2 2 0 0 1 2.8 0l3.2 3.2a2 2 0 0 1 0 2.8L11 20.5H7.5L5 18a2 2 0 0 1 0-3.5Z"/><path d="M9 10.5l6.5 6.5M11 20.5h8"/>`)

	iconCopySVG = parseIcon(`<rect x="8" y="8" width="12" height="12" rx="2"/><path d="M16 8V6a2 2 0 00-2-2H6a2 2 0 00-2 2v8a2 2 0 002 2h2"/>`)

	iconRefreshSVG = parseIcon(`<path d="M20 12a8 8 0 10-2.6 5.9"/><path d="M20 4v5h-5"/>`)

	iconDownloadSVG = parseIcon(`<path d="M12 4v11M7 11l5 5 5-5M4 20h16"/>`)

	iconUploadSVG = parseIcon(`<path d="M12 20V9M7 13l5-5 5 5M4 4h16"/>`)

	iconGridSVG = parseIcon(`<rect x="3.5" y="3.5" width="7" height="7" rx="1.5"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.5"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.5"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.5"/>`)

	iconOperationSVG = parseIcon(`<path d="M5 9h14l-3-3M19 15H5l3 3"/><circle cx="12" cy="12" r="1" fill="currentColor"/>`)

	iconDataAnalysisSVG = parseIcon(`<path d="M4 20V10M10 20V4M16 20v-7M22 20H2"/>`)

	iconTrendSVG = parseIcon(`<path d="M3 17l6-6 4 4 8-8"/><path d="M15 7h6v6"/>`)

	iconBackSVG = parseIcon(`<path d="M15 5l-7 7 7 7"/>`)

	iconLinkSVG = parseIcon(`<path d="M10 14a4 4 0 005.7 0l3-3a4 4 0 00-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 00-5.7 0l-3 3a4 4 0 005.7 5.7l1-1"/>`)

	iconDocumentSVG = parseIcon(`<path d="M6 3h8l4 4v14H6V3z"/><path d="M14 3v4h4M9 12h6M9 16h6"/>`)

	iconDocumentAddSVG = parseIcon(`<path d="M6 3h8l4 4v14H6V3z"/><path d="M14 3v4h4M12 11v6M9 14h6"/>`)

	iconKeySVG = parseIcon(`<circle cx="8" cy="15" r="4"/><path d="M11 12l8-8 2 2-2 2 2 2-3 3-2-2-2 2"/>`)

	iconWarningSVG = parseIcon(`<path d="M12 4l9 16H3l9-16z"/><path d="M12 10v4M12 17h.01"/>`)

	iconLockSVG = parseIcon(`<rect x="5" y="11" width="14" height="10" rx="2"/><path d="M8 11V8a4 4 0 018 0v3"/>`)

	iconClockSVG = parseIcon(`<circle cx="12" cy="12" r="8.5"/><path d="M12 7v5l3 2"/>`)

	iconSwitchSVG = parseIcon(`<path d="M4 8h16M4 16h16"/><circle cx="9" cy="8" r="2" fill="currentColor"/><circle cx="15" cy="16" r="2" fill="currentColor"/>`)

	iconPlatformSVG = parseIcon(`<rect x="3" y="4" width="18" height="12" rx="2"/><path d="M8 20h8M12 16v4"/>`)

	iconCpuSVG = parseIcon(`<rect x="7" y="7" width="10" height="10" rx="2"/><path d="M4 10h3M4 14h3M17 10h3M17 14h3M10 4v3M14 4v3M10 17v3M14 17v3"/>`)

	iconCoinSVG = parseIcon(`<ellipse cx="12" cy="6" rx="7" ry="3"/><path d="M5 6v6c0 1.7 3.1 3 7 3s7-1.3 7-3V6"/><path d="M5 12v6c0 1.7 3.1 3 7 3s7-1.3 7-3v-6"/>`)

	iconUserSVG = parseIcon(`<circle cx="12" cy="8" r="4"/><path d="M4 20a8 8 0 0116 0"/>`)

	iconListSVG = parseIcon(`<path d="M8 6h12M8 12h12M8 18h12M4 6h.01M4 12h.01M4 18h.01"/>`)

	iconSettingSVG = parseIcon(`<circle cx="12" cy="12" r="3"/><path d="M12 2.5v3M12 18.5v3M2.5 12h3M18.5 12h3M5.3 5.3l2.1 2.1M16.6 16.6l2.1 2.1M18.7 5.3l-2.1 2.1M7.4 16.6l-2.1 2.1"/>`)

	iconInfoSVG = parseIcon(`<circle cx="12" cy="12" r="9"/><path d="M12 11v6M12 7.5h.01"/>`)

	iconBoxSVG = parseIcon(`<path d="M12 3l8 4.5v9L12 21l-8-4.5v-9L12 3z"/><path d="M4 7.5l8 4.5 8-4.5M12 12v9"/>`)

	iconTimerSVG = parseIcon(`<circle cx="12" cy="13" r="7.5"/><path d="M12 9v4l2.5 1.5M9 2h6"/>`)

	iconNotebookSVG = parseIcon(`<rect x="5" y="3" width="14" height="18" rx="2"/><path d="M9 8h6M9 12h6M9 16h4"/>`)

	iconMagicSVG = parseIcon(`<path d="M5 19L15 9M17 7l2-2M9 4l1 3M4 10l3 1M15 14l2 2M19 11l-1 2"/>`)

	/* 工具扳手（Element Plus Tools）与偏好设置图标对应。 */
	iconToolsSVG = parseIcon(`<path d="M14.7 6.3a4 4 0 0 0 5 5L14 17a3 3 0 0 1-4.2-4.2l5.1-5.1"/><path d="M9.5 13.5L4 19"/>`)

	iconChevronDownSVG  = parseIcon(`<path d="M6 9l6 6 6-6"/>`)
	iconChevronRightSVG = parseIcon(`<path d="M9 6l6 6-6 6"/>`)

	iconRankSVG = parseIcon(`<circle cx="9" cy="6" r="1.2" fill="currentColor"/><circle cx="15" cy="6" r="1.2" fill="currentColor"/><circle cx="9" cy="12" r="1.2" fill="currentColor"/><circle cx="15" cy="12" r="1.2" fill="currentColor"/><circle cx="9" cy="18" r="1.2" fill="currentColor"/><circle cx="15" cy="18" r="1.2" fill="currentColor"/>`)

	iconCheckSVG = parseIcon(`<path d="M5 12l5 5L20 7"/>`)
)
