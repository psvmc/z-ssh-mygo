package appui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"z-ssh-mygo/backend/internal/terminal"
)

func TestProjectLogView(t *testing.T) {
	for _, tc := range []struct {
		theme string
		width float32
	}{{"light", 1200}, {"dark", 800}} {
		t.Run(tc.theme, func(t *testing.T) {
			a := newTestApp(t)
			old := ansiDark
			defer func() { ansiDark = old }()
			open := ui.NewSignal(true)
			source := projectLogSource{
				browse: func(dir string) (string, []FileItem, error) {
					if dir != "/srv/api/logs" {
						return "", nil, errors.New("目录不存在")
					}
					var files []FileItem
					for i, name := range []string{"archive", "application.log", "access.log", "application.log.1", "error.log", "gc.log", "startup.log", "trace.log", "worker.log"} {
						files = append(files, FileItem{Name: name, Path: dir + "/" + name, IsDir: i == 0, Size: int64(2000000*i + 158), ModTime: "2026-12-30 13:10"})
					}
					return dir, files, nil
				},
				analyze: func(file string, n int) (terminal.LogAnalysisResult, error) {
					if file != "/srv/api/logs/application.log" || n != 2000 {
						return terminal.LogAnalysisResult{}, errors.New("错误的分析目标")
					}
					return terminal.LogAnalysisResult{File: file, Lines: n, Items: []terminal.LogAnalysisItem{
						{Level: "ERROR", Message: "Database connection timed out after 30s\njava.sql.SQLException: Connection refused", Count: 23},
						{Level: "WARN", Message: "Slow request detected for /api/orders", Count: 14},
						{Level: "ERROR", Message: "无法加载支付服务配置，连接被拒绝", Count: 8},
						{Level: "WARN", Message: "Retrying connection to Redis", Count: 5},
						{Level: "WARN", Message: "Request exceeded the configured timeout", Count: 3},
						{Level: "ERROR", Message: "Failed to publish event to message queue", Count: 2},
					}}, nil
				},
			}
			v := ui.NewTester(func() {
				a.post = ui.Current().Post
				applyTheme(ui.Current(), tc.theme)
				dialogWithClose(open, func(panel ui.Element) {
					projectLogView(a, panel, "生产环境 · API 服务", "/srv/api/logs", "", source)
				})
			}, tc.width, 700)
			wait := func(text string) {
				t.Helper()
				for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
					v.Frame()
					if v.HasExactText(text) {
						return
					}
					time.Sleep(time.Millisecond)
				}
				t.Fatal(text, v.Texts())
			}
			click := func(text string) {
				t.Helper()
				if err := v.Click(text); err != nil {
					t.Fatal(err, v.Texts())
				}
				v.Frame()
			}
			wait("application.log")
			v.Frame()
			click("application.log")
			click("分析")
			wait("6 种消息，共出现 55 次")
			v.Frame()
			click("筛选日志级别：ERROR")
			wait("3 种消息，共出现 33 次")
			click("详情")
			wait("复制消息")
			if err := v.Click("关闭弹窗"); err != nil {
				t.Fatal(err)
			}
			v.Frame()
		})
	}
}
func TestProjectLogFilters(t *testing.T) {
	list := []terminal.LogAnalysisItem{{Level: "WARN", Message: "DB Timeout", Count: 1}, {Level: "ERROR", Message: "db timeout", Count: 2}}
	if got := filterLogIssues(list, "ERROR", " TIMEOUT ", ui.SortOrder{}); len(got) != 1 || got[0].Count != 2 {
		t.Fatal(got)
	}
	if got := filterLogIssues(list, "", "", ui.SortOrder{Column: "出现次数", Descending: true}); got[0].Count != 2 || list[0].Count != 1 {
		t.Fatal(got)
	}
	for _, v := range []string{"0", "20001", "-1", "abc", strings.Repeat("9", 40)} {
		if _, err := logLineLimit(v); err == nil {
			t.Fatal(v)
		}
	}
	if n, err := logLineLimit(" 20000 "); err != nil || n != 20000 {
		t.Fatal(n, err)
	}
}
