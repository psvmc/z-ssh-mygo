package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDialogTableRows(t *testing.T) {
	old := ansiDark
	defer func() { ansiDark = old }()
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			selected := ui.NewSignal("")
			tt := ui.NewTester(func() {
				applyTheme(ui.Current(), theme)
				dialogTable([]string{"nginx", "redis"}, func(name string) string { return name },
					[]ui.TableColumn{{Title: "服务"}}, func(name string, col int) {
						ui.Text(name)
					}).Select(selected)
			}, 480, 240)
			defer tt.Close()
			tt.Frame()
			first, ok := tt.Find("nginx")
			second, found := tt.Find("redis")
			if !ok || !found || second.Y-first.Y != 40 {
				t.Fatalf("unexpected row layout: %v %v", first, second)
			}
			// 避开文字，从两行中心的中点检查实际绘制出来的分割线。
			y := int((first.Y + first.H/2 + second.Y + second.H/2) / 2)
			img := tt.Image()
			normal := img.RGBAAt(240, y-12)
			if img.RGBAAt(240, y) == normal && img.RGBAAt(240, y-1) == normal {
				t.Fatal("missing row divider")
			}
			if err := tt.Click("nginx"); err != nil {
				t.Fatal(err)
			}
			if err := tt.Hover("redis"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if selected.Peek() != "nginx" {
				t.Fatalf("unexpected selection %q", selected.Peek())
			}
			img = tt.Image()
			chosen, hovered := img.RGBAAt(240, y-12), img.RGBAAt(240, y+12)
			if chosen == normal || hovered == normal || chosen == hovered {
				t.Fatalf("indistinguishable rows: normal=%v selected=%v hovered=%v", normal, chosen, hovered)
			}
		})
	}
}
