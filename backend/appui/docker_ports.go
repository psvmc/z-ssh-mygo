package appui

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 优先展示已发布的端口。同一映射的 IPv4 和 IPv6 通配监听只占一个名额。
func dockerPortSummary(raw string) (label string, published bool, extra int) {
	seen := make(map[string]bool)
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" || item == "-" {
			continue
		}
		key := item
		for _, prefix := range []string{"0.0.0.0:", "[::]:", ":::", "*:"} {
			if strings.HasPrefix(item, prefix) {
				key = strings.TrimPrefix(item, prefix)
				break
			}
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		host, target, mapped := strings.Cut(key, "->")
		if !mapped {
			if label == "" {
				label = item
			}
			continue
		}
		if !published {
			host = host[strings.LastIndexByte(host, ':')+1:]
			label = host + " → " + strings.TrimSuffix(target, "/tcp")
			published = true
		}
	}
	return label, published, max(0, len(seen)-1)
}

func dockerPortCell(raw string) {
	label, published, extra := dockerPortSummary(raw)
	if label == "" {
		ui.Text("—").Style(subtleSt)
		return
	}
	fg, bg := colTextMuted, colMuted
	if published {
		fg, bg = colInfoText, colInfoSoft
	}
	tip := "端口明细（主机 → 容器）\n" + strings.ReplaceAll(raw, ",", "\n") + "\n双击复制完整端口信息"
	ui.Row().Style(s.Align(s.Center), s.Gap(4), s.MinWidth(0), s.MaxWidth(s.Percent(100)), s.Cursor(s.CursorPointer)).
		Tooltip(tip).OnPointer(func(e ui.PointerEvent) {
		if e.Kind == ui.PointerPress && e.Button == 0 && e.Clicks == 2 {
			ui.Current().WriteClipboard(raw)
			toast("已复制端口信息")
		}
	}).Children(func() {
		ui.Box().Style(s.MinWidth(0), s.Padding(3, 6), s.Radius(5), s.Background(bg)).Children(func() {
			ui.Text(label).Style(monoSt, s.FontSize(12), s.TextColor(fg), s.SingleLine(true), s.MinWidth(0))
		})
		if extra > 0 {
			ui.Textf("+%d", extra).Style(subtleSt, s.FontSize(11), s.Shrink(0))
		}
	})
}
