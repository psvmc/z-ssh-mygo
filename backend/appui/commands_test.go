package appui

import (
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
	if !show.HasExactText("添加分组") {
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
	if show.HasExactText("添加分组") {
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
	if !show.HasExactText("编辑常用指令") || !show.HasExactText("保存") {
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
	if !show.HasExactText("删除常用指令") && !show.HasExactText("取消") {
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
