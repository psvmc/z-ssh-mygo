package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var uploadCloud = parseIcon(`<path d="M6 17a4.5 4.5 0 0 1-.6-8.9A6.5 6.5 0 0 1 18 7a5 5 0 0 1 .3 10"/><path d="M12 21V10m-4 4 4-4 4 4"/>`)

func fileDropOverlay(dir string) {
	title, hint := "松开即可上传", "支持文件和文件夹"
	glyph, fg, edge, soft := uploadCloud, drawerGreen, colAccent, colAccentSoft
	shade := s.LightDark(s.RGBA(237, 253, 244, .91), s.RGBA(32, 55, 54, .94))
	if dir == "" {
		title, hint = "暂时无法上传", "请先加载远程目录"
		glyph, fg, edge, soft = iconWarningSVG, colWarningText, colWarningText, colWarningSoft
		shade = s.LightDark(s.RGBA(255, 249, 235, .94), s.RGBA(55, 47, 38, .94))
	}
	ui.Column().Label("拖放上传区域").Style(s.Position(s.Absolute), s.Top(5), s.Bottom(5), s.Left(5), s.Right(5), s.Radius(12), s.Background(shade), s.Padding(16), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).
		DrawOver(func(p *ui.Painter, r ui.Rect) { p.StrokeDashed(r, edge, 12, 2) }).Children(func() {
		ui.Box().Style(s.Width(64), s.Height(64), s.Radius(32), s.Background(soft), s.Align(s.Center), s.Justify(s.Center)).Children(func() { drawerGlyph(glyph, 34, fg) })
		ui.Text(title).Style(s.FontSize(17), s.FontWeight(s.Semibold), s.TextColor(fg))
		ui.Text(hint).Style(s.FontSize(12), s.TextColor(colTextMuted))
		if dir == "" {
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.MaxWidth(360), s.Padding(12, 14), s.Radius(10), s.BorderWidth(1), s.BorderColor(colBorder), s.Background(colSurface), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				drawerGlyph(iconFolderOpenSVG, 15, fg)
				ui.Text("上传到当前目录").Style(subtleSt)
			})
			ui.Text(dir).Style(monoSt, s.FontSize(13), s.TextColor(colText), s.Width(s.Fill), s.TextAlign(s.Center), s.BreakAll(true), s.MaxLines(4))
		})
	})
}
