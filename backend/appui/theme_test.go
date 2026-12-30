package appui

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPrefsDialogThemes(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		t.Run(theme, func(t *testing.T) {
			a := newTestApp(t)
			a.Settings.Set(SettingsData{AppTheme: theme, DefaultEditor: `C:\Program Files\Microsoft VS Code\Code.exe`, DownloadDir: `D:\Downloads\Z_SSH_ROOT`})
			a.initModels()
			a.prefsModel.fill(a)
			show := ui.NewTester(func() {
				a.post = ui.Current().Post
				applyTheme(ui.Current(), theme)
				ui.Column().Style(rootCol).Children(func() { preferencesDialog(a, a.prefsModel) })
			}, 1280, 720)
			a.PrefsDialog.Set(true)
			show.Frame()
			for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
				show.Frame()
				if show.HasExactText("外观") {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			for _, want := range []string{"偏好设置", "外观", "亮色", "暗色", "路径与行为", "文档打开程序", "下载目录", "分组服务器", "软件更新", "检查更新", "取消", "保存设置"} {
				if !show.HasExactText(want) {
					t.Fatalf("missing %q: %v", want, show.Texts())
				}
			}
			// 点击主题卡片切换模型信号
			before := a.prefsModel.theme.Peek()
			target := "暗色"
			if before == 1 {
				target = "亮色"
			}
			if err := show.Click(target); err != nil {
				t.Fatal(err, show.Texts())
			}
			show.Frame()
			if a.prefsModel.theme.Peek() == before {
				t.Fatalf("theme unchanged after clicking %s", target)
			}
			show.Close()
		})
	}
}

func TestDarkThemeControlColors(t *testing.T) {
	prev := ansiDark
	defer func() { ansiDark = prev }()
	var th ui.Theme
	show := ui.NewTester(func() {
		applyTheme(ui.Current(), "dark")
		th = *ui.Current().Theme()
		ui.Text("主题预览")
	}, 400, 200)
	defer show.Close()
	luminance := func(c style.Color) float64 {
		channel := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+.055)/1.055, 2.4)
		}
		return .2126*channel(c.R) + .7152*channel(c.G) + .0722*channel(c.B)
	}
	if !(luminance(th.Background) < luminance(nightPanel) && luminance(nightPanel) < luminance(th.Surface)) {
		t.Fatal("dark controls must stand out from the panel and background")
	}
	for _, pair := range []struct {
		name   string
		fg, bg style.Color
	}{
		{"正文", th.Text, nightPanel}, {"输入提示", th.TextMuted, th.Surface},
		{"主按钮", th.AccentText, th.Accent}, {"气泡", th.InverseText, th.Inverse},
		{"终端", ansiPaletteDark[7], nightTerminal}, {"警告", th.Warning, nightPanel}, {"错误", th.Danger, nightPanel},
	} {
		a, b := luminance(pair.fg), luminance(pair.bg)
		ratio := (max(a, b) + .05) / (min(a, b) + .05)
		if ratio < 4.5 {
			t.Errorf("%s contrast %.2f", pair.name, ratio)
		}
	}
}
