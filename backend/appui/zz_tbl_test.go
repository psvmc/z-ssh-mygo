package appui

import (
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestZZTableLayout(t *testing.T) {
	cols := []ui.TableColumn{
		{Title: "服务名", Width: 0, MinWidth: 190, Sortable: true},
		{Title: "服务地址", Width: 0, MinWidth: 220, Sortable: true},
		{Title: "描述", Width: 0, MinWidth: 180},
		{Title: "状态", Width: 120, Sortable: true},
		{Title: "操作", Width: 210, Align: s.Center},
	}
	rows := []serviceItem{
		{Name: "nginx.service", Address: "/etc/systemd/system/nginx.service", Description: "Nginx web server", State: "running"},
		{Name: "mysql.service", Address: "/etc/systemd/system/mysql.service", Description: "MySQL database", State: "failed"},
	}
	show := ui.NewTester(func() {
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill))).Children(func() {
			ui.Table(rows, func(v serviceItem) string { return v.Name }, cols, func(v serviceItem, col int) {
				ui.Text([]string{v.Name, v.Address, v.Description, v.State, "操作"}[col])
			}).Label("服务列表")
		})
	}, 1000, 600)
	show.Frame()
	for _, lbl := range []string{"服务名", "服务地址", "描述", "状态", "操作"} {
		r, ok := show.Find(lbl)
		t.Logf("%s => %+v ok=%v", lbl, r, ok)
	}
	t.Logf("texts: %v", show.Texts())
}
