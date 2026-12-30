package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTerminalActionsFit(t *testing.T) {
	a := newTestApp(t)
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			old := ansiDark
			defer func() { ansiDark = old }()
			tab := newTerminalTab("id", 1, "杭州生产环境测试服务器", "", "/", nil)
			tab.AuthMethod.Set("password")
			tab.Tasks.Set([]*fileTask{{finished: ui.NewSignal(false)}})
			tt := ui.NewTester(func() { applyTheme(ui.Current(), theme); terminalToolbarView(a, tab) }, 876, 58)
			defer tt.Close()
			tt.Frame()
			var right float32
			for _, label := range []string{"已连接", "重连", "清屏", "常用工具", "常用指令", "服务统计", "上传公钥", "任务", "隐藏文件"} {
				r, ok := tt.Find(label)
				if !ok || r.X < right || r.X+r.W > 876 {
					t.Errorf("%s %v after %v", label, r, right)
				}
				right = r.X + r.W
			}
			if !tt.HasExactText("1") {
				t.Fatal(tt.Texts())
			}
			if err := tt.Click("隐藏文件"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if !tt.HasExactText("显示文件") {
				t.Fatal(tt.Texts())
			}
			if err := tt.Click("任务"); err != nil || !tab.TaskOpen.Peek() {
				t.Fatal(err)
			}
		})
	}
}
