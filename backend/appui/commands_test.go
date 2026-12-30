package appui

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// waitText 驱动 Tester 直到出现指定文本或超时，返回是否出现。
func waitText(t *testing.T, show *ui.Tester, text string, timeout time.Duration) bool {
	t.Helper()
	end := time.Now().Add(timeout)
	for {
		show.Frame()
		if show.HasExactText(text) {
			return true
		}
		if time.Now().After(end) {
			return false
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestQuickCommandDialogFlow(t *testing.T) {
	a := newTestApp(t)
	var g struct{ Data quickGroupItem }
	if err := a.Client.Post(commandGroups, map[string]string{"name": "运维"}, &g); err != nil {
		t.Fatal(err)
	}
	for _, v := range []quickCommandItem{
		{GroupID: g.Data.ID, Name: "查磁盘", Command: "df -h"},
		{GroupID: g.Data.ID, Name: "看内存", Command: "free -m"},
	} {
		if err := a.Client.Post(commandPath, v, nil); err != nil {
			t.Fatal(err)
		}
	}
	show := ui.NewTester(func() { a.post = ui.Current().Post; quickCommandDialog(a) }, 1280, 720)
	a.QuickCmdDialog.Set(true)
	if !waitText(t, show, "运维", 2*time.Second) {
		t.Fatal(show.Texts())
	}
	if err := show.Click("运维"); err != nil {
		t.Fatal(err, show.Texts())
	}
	if !waitText(t, show, "查磁盘", 2*time.Second) {
		t.Fatal(show.Texts())
	}
	// 分组数量在未选中时显示为该分组的指令数；选中时显示编辑/删除按钮
	if !show.HasExactText("0") || !show.HasExactText("查磁盘") || !show.HasExactText("看内存") {
		t.Fatal(show.Texts())
	}

	// 添加分组：打开表单、字数限制提示
	if err := show.Click("＋ 添加"); err != nil {
		t.Fatal(err, show.Texts())
	}
	show.Frame()
	if !show.HasExactText("添加") {
		t.Fatal(show.Texts())
	}
	if err := show.Focus("如：运维"); err != nil {
		t.Fatal(err)
	}
	show.Type("调试环境")
	show.Frame()
	if err := show.Click("保存"); err != nil {
		t.Fatal(err, show.Texts())
	}
	show.Frame()
	if !waitText(t, show, "调试环境", 2*time.Second) {
		t.Fatal(show.Texts())
	}
	// 表单已关闭
	if show.HasExactText("添加") {
		t.Fatal(show.Texts())
	}
	// 新增分组后自动选中新建的分组（参考 data.data.id）
	if !show.HasExactText("当前分组暂无指令") {
		t.Fatal(show.Texts())
	}

	// 切回「运维」分组后打开编辑指令表单
	if err := show.Click("运维"); err != nil {
		t.Fatal(err, show.Texts())
	}
	if !waitText(t, show, "查磁盘", 2*time.Second) {
		t.Fatal(show.Texts())
	}
	if err := show.Click("编辑"); err != nil {
		t.Fatal(err, show.Texts())
	}
	show.Frame()
	if !show.HasExactText("编辑") || !show.HasExactText("保存") {
		t.Fatal(show.Texts())
	}
	if err := show.Click("取消"); err != nil {
		t.Fatal(err, show.Texts())
	}
	show.Frame()

	// 删除指令确认框
	if err := show.Click("删除"); err != nil {
		t.Fatal(err, show.Texts())
	}
	show.Frame()
	if !show.HasExactText("删除") || !show.HasExactText("取消") {
		t.Fatal(show.Texts())
	}
	if err := show.Click("取消"); err != nil {
		t.Fatal(err, show.Texts())
	}
	show.Frame()
}

func TestQuickCommandRunAndReorder(t *testing.T) {
	a := newTestApp(t)
	var g struct{ Data quickGroupItem }
	if err := a.Client.Post(commandGroups, map[string]string{"name": "运维"}, &g); err != nil {
		t.Fatal(err)
	}
	for _, v := range []quickCommandItem{
		{GroupID: g.Data.ID, Name: "查磁盘", Command: "df -h"},
		{GroupID: g.Data.ID, Name: "看内存", Command: "free -m"},
	} {
		if err := a.Client.Post(commandPath, v, nil); err != nil {
			t.Fatal(err)
		}
	}
	// 校验后端返回顺序与 sort_order
	var list struct{ Data []quickCommandItem }
	if err := a.Client.Get(commandPath, &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Data) != 2 || list.Data[0].Name != "查磁盘" || list.Data[0].SortOrder != 0 || list.Data[1].SortOrder != 1 {
		t.Fatalf("%+v", list.Data)
	}
	ids := []int64{list.Data[1].ID, list.Data[0].ID}
	if err := a.Client.Post(commandPath+"/reorder", map[string]any{"group_id": g.Data.ID, "ids": ids}, nil); err != nil {
		t.Fatal(err)
	}
	if err := a.Client.Get(commandPath, &list); err != nil {
		t.Fatal(err)
	}
	if list.Data[0].ID != ids[0] || list.Data[1].ID != ids[1] {
		t.Fatalf("reorder failed: %+v", list.Data)
	}
}

func TestQuickCommandOptions(t *testing.T) {
	options, labels := quickGroupOptions([]quickGroupItem{{ID: 7, Name: "运维"}, {ID: 9, Name: "开发"}})
	if strings.Join(options, ",") != "7,9" || strings.Join(labels, ",") != "运维,开发" {
		t.Fatal(options, labels)
	}
}

func TestQuickCommandHoverAndDrag(t *testing.T) {
	a := newTestApp(t)
	var g struct{ Data quickGroupItem }
	for _, name := range []string{"测试分组", "常用操作"} {
		if err := a.Client.Post(commandGroups, map[string]string{"name": name}, &g); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"甲", "乙", "丙"} {
		if err := a.Client.Post(commandPath, quickCommandItem{GroupID: g.Data.ID, Name: name, Command: "pwd"}, nil); err != nil {
			t.Fatal(err)
		}
	}
	tt := ui.NewTester(func() { a.post = ui.Current().Post; quickCommandDialog(a) }, 1000, 650)
	a.QuickCmdDialog.Set(true)
	if !waitText(t, tt, "常用操作", 2*time.Second) {
		t.Fatal(tt.Texts())
	}
	rect := func(label string) ui.Rect {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatal(label, tt.Texts())
		}
		return r
	}
	before, next := rect("测试分组"), rect("常用操作")
	if err := tt.Hover("测试分组"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if before != rect("测试分组") || next != rect("常用操作") {
		t.Fatal("group layout moved on hover")
	}
	if err := tt.Click("常用操作"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	drag := func(src, dst string, dy float32) {
		t.Helper()
		from, to := rect("拖拽排序 "+src), rect("拖拽排序 "+dst)
		tt.Drag(ui.Point{X: from.X + 10, Y: from.Y + 14}, ui.Point{X: to.X + 50, Y: to.Y + 14 + dy})
		tt.Frame()
		if (rect(src).Y > rect(dst).Y) != (dy > 0) {
			t.Fatalf("drag %s to %s: %v", src, dst, tt.Texts())
		}
	}
	drag("甲", "乙", 10)
	drag("丙", "乙", -10)
	var list struct{ Data []quickCommandItem }
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); {
		if err := a.Client.Get(commandPath, &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Data) == 3 && list.Data[0].Name == "丙" && list.Data[1].Name == "乙" && list.Data[2].Name == "甲" {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("order not saved: %+v", list)
}

func TestCommandDropZones(t *testing.T) {
	list := []quickCommandItem{{ID: 1, Name: "甲", Command: "cmd-A"}, {ID: 2, Name: "乙", Command: "cmd-B"}, {ID: 3, Name: "丙", Command: "cmd-C"}}
	var src, dst, ran int64
	var after bool
	scroll := ui.NewScrollState()
	tt := ui.NewTester(func() {
		quickCommandRows(list, scroll, func(a, b int64, last bool) { src, dst, after = a, b, last }, func(v quickCommandItem) { ran = v.ID }, func(*quickCommandItem) {}, func(quickCommandItem) {})
	}, 720, 400)
	defer tt.Close()
	point := func(name string) ui.Point {
		r, ok := tt.Find(name)
		if !ok {
			t.Fatal(name)
		}
		return ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
	}
	a, b, c := point("甲"), point("拖拽排序 乙"), point("拖拽排序 丙")
	tt.Drag(a, b)
	if src != 1 || dst != 3 || after {
		t.Fatalf("adjacent move %d %d %v", src, dst, after)
	}
	tt.Drag(point("cmd-C"), ui.Point{X: a.X, Y: b.Y - (c.Y-b.Y)/2})
	if src != 3 || dst != 2 || after {
		t.Fatalf("gap %d %d %v", src, dst, after)
	}
	tt.Drag(a, ui.Point{X: a.X, Y: 340})
	if src != 1 || dst != 3 || !after {
		t.Fatalf("end %d %d %v", src, dst, after)
	}
	if ran != 0 {
		t.Fatal("drag executed a command")
	}
	tt.PressButton(a, 0, 2)
	tt.ReleaseButton(a, 0)
	tt.Frame()
	if ran != 1 {
		t.Fatal("double-click failed")
	}
}

func TestCommandScrollAfterDrop(t *testing.T) {
	scroll := ui.NewScrollState()
	var list []quickCommandItem
	for i := 1; i <= 22; i++ {
		list = append(list, quickCommandItem{ID: int64(i), Name: "命令" + strconv.Itoa(i), Command: "pwd"})
	}
	items := ui.NewSignalFunc(list, nil)
	var moved bool
	tt := ui.NewTester(func() {
		ui.Dynamic(func() {
			quickCommandRows(items.Get(), scroll, func(src, dst int64, after bool) {
				if src != 8 || dst != 10 || after {
					t.Errorf("wrong drop %d %d %v", src, dst, after)
					return
				}
				next := append([]quickCommandItem(nil), list...)
				next[7], next[8] = next[8], next[7]
				items.Set(next)
				moved = true
			}, func(quickCommandItem) { t.Error("unexpected execution") }, func(*quickCommandItem) {}, func(quickCommandItem) {})
		})
	}, 700, 350)
	defer tt.Close()
	scroll.ScrollTo(0, 385)
	tt.Frame()
	tt.Frame()
	y := scroll.Y()
	if y == 0 {
		t.Fatal("list did not scroll")
	}
	first, ok := tt.Find("拖拽排序 命令8")
	second, found := tt.Find("拖拽排序 命令9")
	if !ok || !found {
		t.Fatal("missing rows")
	}
	tt.Drag(ui.Point{X: first.X + 12, Y: first.Y + 14}, ui.Point{X: second.X + 50, Y: second.Y + 17})
	tt.Frame()
	if !moved || scroll.Y() != y {
		t.Fatalf("moved=%v, scroll %v -> %v", moved, y, scroll.Y())
	}
}
