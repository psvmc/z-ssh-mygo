package appui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"time"
)

func (a *App) confirmHost(addr, old, next string) bool {
	answer := make(chan bool, 1)
	expired := make(chan struct{})
	a.schedule(func() {
		select {
		case <-expired:
			return
		default:
		}
		open := ui.NewSignal(true)
		dialogWithClose(open, func(panel ui.Element) {
			approved := false
			ui.OnCleanup(func() { answer <- approved })
			timer := time.AfterFunc(90*time.Second, func() { a.schedule(func() { open.Set(false) }) })
			ui.OnCleanup(func() { timer.Stop() })
			panel.Style(s.Of(dialogSt, s.Width(580), s.MaxWidth(s.Percent(96))))
			title, ok := "首次连接 · 验证 SSH 主机", "信任并连接"
			if old != "" {
				title, ok = "警告 · SSH 主机指纹已变化", "更新指纹并连接"
			}
			ui.Row().Style(dialogHeaderSt).Children(func() { ui.Text(title).Style(titleSt) })
			ui.Column().Style(dialogBodySt).Children(func() {
				ui.Text(addr).Style(h2St)
				if old != "" {
					ui.Text("原指纹").Style(subtleSt)
					ui.Text(old).Style(s.TextColor(colDangerText))
				}
				ui.Text("当前指纹").Style(subtleSt)
				ui.Text(next).Style(s.TextColor(colText))
				ui.Text("请通过服务器控制台或管理员核对指纹。无法确认时请取消连接。").Style(subtleSt)
			})
			formFooter(func() {
				dlgDefaultButton("取消", func() { open.Set(false) }).AutoFocus()
				dlgPrimaryButton(ok, func() { approved = true; open.Set(false) })
			})
		})
	})
	select {
	case ok := <-answer:
		return ok
	case <-time.After(95 * time.Second):
		close(expired)
		return false
	}
}
