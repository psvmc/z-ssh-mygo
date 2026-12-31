package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 按钮按操作含义选色，按使用位置选尺寸。
type buttonKind uint8

const (
	btnDefault buttonKind = iota
	btnPrimary
	btnSuccess
	btnInfo
	btnWarning
	btnDanger
	btnViolet
	btnCyan
	btnRose
)

type buttonSize uint8

const (
	btnRegular buttonSize = iota
	btnToolbar
	btnList
)

type buttonPalette struct{ text, fill, border, hover s.Color }

func tintedButton(text, tint, night s.Color) buttonPalette {
	return buttonPalette{
		text:   s.LightDark(text, night),
		fill:   s.LightDark(tint.Alpha(.10), night.Alpha(.10)),
		border: s.LightDark(tint.Alpha(.30), night.Alpha(.32)),
		hover:  s.LightDark(tint.Alpha(.18), night.Alpha(.20)),
	}
}

var buttonColors = [...]buttonPalette{
	btnDefault: {colText, colSurface, colBorder, colSidebarHover},
	btnPrimary: {colAccentWhite, colAccent, colAccent, colAccentHover},
	btnSuccess: {s.LightDark(s.Hex("#116d39"), nightAccentHover), colAccentSoft, s.LightDark(s.RGBA(34, 197, 94, .32), nightAccent.Alpha(.36)), s.LightDark(s.RGBA(34, 197, 94, .21), nightAccent.Alpha(.22))},
	btnInfo:    {colInfoText, colInfoSoft, colInfoBorder, s.RGBA(59, 130, 246, .2)},
	btnWarning: {s.LightDark(s.Hex("#a65308"), nightWarning), colWarningSoft, s.LightDark(s.RGBA(217, 119, 6, .32), nightWarning.Alpha(.32)), s.LightDark(s.RGBA(245, 158, 11, .2), nightWarning.Alpha(.2))},
	btnDanger:  {colDangerText, colDangerSoft, s.LightDark(s.RGBA(239, 68, 68, .3), nightDanger.Alpha(.32)), s.RGBA(239, 68, 68, .18)},
	btnViolet:  tintedButton(s.Hex("#6940ac"), s.Hex("#8b5cf6"), s.Hex("#c5aff0")),
	btnCyan:    tintedButton(s.Hex("#09687b"), s.Hex("#0891b2"), s.Hex("#85cdda")),
	btnRose:    tintedButton(s.Hex("#a13769"), s.Hex("#db4b90"), s.Hex("#e6a7c7")),
}

func buttonStyle(kind buttonKind, size buttonSize) s.Attr {
	height, padding, font, radius := float32(32), float32(14), float32(13), float32(6)
	switch size {
	case btnToolbar:
		height, padding, font = 28, 10, 12
	case btnList:
		height, padding, font, radius = 24, 7, 12, 6
	}
	c := buttonColors[kind]
	return s.Of(s.Height(height), s.MinHeight(height), s.Padding(0, padding), s.FontSize(font),
		s.Radius(radius), s.BorderWidth(1), s.BorderColor(c.border), s.Background(c.fill),
		s.TextColor(c.text), s.Cursor(s.CursorPointer), s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(c.hover)), s.Pressed(s.Background(c.hover), s.Opacity(.8)))
}

func actionButton(label string, kind buttonKind, size buttonSize, click func()) ui.Element {
	if kind == btnPrimary {
		return ui.PrimaryButton(label).Style(buttonStyle(kind, size)).OnClick(click)
	}
	return ui.Button(label).Style(buttonStyle(kind, size)).OnClick(click)
}

func listButton(label string, kind buttonKind, click func()) ui.Element {
	return actionButton(label, kind, btnList, click)
}
