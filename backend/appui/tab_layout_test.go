package appui

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTabTitleTruncatesBeforeCloseButton(t *testing.T) {
	a := newTestApp(t)
	name := strings.Repeat("超长服务器名称-very-long-server-name-", 3)
	tab := newTerminalTab("x", 1, name, "", "", nil)
	a.TerminalTabs.Set([]*TerminalTab{tab})
	a.ActiveTab.Set("x")

	bar := ui.NewTester(a.tabBar, 600, 60)
	defer bar.Close()
	bar.Frame()

	title, ok := bar.Find(name)
	if !ok {
		t.Fatal("title not found", bar.Texts())
	}
	closeBox, ok := bar.Find("关闭 " + name)
	if !ok {
		t.Fatal("close button not found")
	}
	if title.X+title.W > closeBox.X+0.5 {
		t.Fatalf("long title overlaps close button: title=%+v close=%+v", title, closeBox)
	}
	if title.W > 161 {
		t.Fatalf("title wider than 160: %+v", title)
	}
	if err := bar.Click("关闭 " + name); err != nil {
		t.Fatal(err)
	}
	bar.Frame()
	if len(a.TerminalTabs.Peek()) != 0 {
		t.Fatal("close button not clickable")
	}
}

func TestWindowTitleTruncatesLongServerName(t *testing.T) {
	a := newTestApp(t)
	name := strings.Repeat("超长服务器名称-very-long-server-name-", 3)
	const width = float32(380)
	tt := ui.NewTester(func() {
		ui.Column().Style(rootCol).Children(func() { a.windowTitle("服务统计", name) })
	}, width, 40)
	defer tt.Close()
	tt.Frame()

	sub, ok := tt.Find(name)
	if !ok {
		t.Fatal("subtitle not found")
	}
	if sub.X+sub.W > width-3*44+0.5 {
		t.Fatalf("long subtitle overlaps window buttons: %+v", sub)
	}
	if sub.H > 24 {
		t.Fatalf("subtitle should stay on one line: %+v", sub)
	}
}
