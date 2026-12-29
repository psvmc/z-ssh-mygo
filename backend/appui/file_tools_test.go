package appui

import (
	"strings"
	"testing"

	"z-ssh-mygo/backend/internal/terminal"
)

func TestRemotePathHelpers(t *testing.T) {
	if normRemoteDir("/data/tools/") != "/data/tools" || normRemoteDir("") != "/" || normRemoteDir("  /a/b//  ") != "/a/b" {
		t.Fatal("normRemoteDir")
	}
	if joinRemotePath("/", "a") != "/a" || joinRemotePath("/data", "/b") != "/data/b" || joinRemotePath("/data", "") != "/data" {
		t.Fatal("joinRemotePath")
	}
	if !isRemoteSubPath("/data", "/data/x") || !isRemoteSubPath("/data", "/data") || isRemoteSubPath("/data", "/dat") {
		t.Fatal("isRemoteSubPath")
	}
	if shellQuotePath("a'b") != `'a'"'"'b'` {
		t.Fatal(shellQuotePath("a'b"))
	}
}

func TestSortFileItems(t *testing.T) {
	list := []FileItem{
		{Name: "b.txt", Path: "/b.txt"},
		{Name: "zeta", Path: "/zeta", IsDir: true},
		{Name: "link", Path: "/link", IsSymlink: true},
		{Name: "alpha", Path: "/alpha", IsDir: true},
	}
	got := sortFileItems(list, true)
	if len(got) != 3 || got[0].Name != "alpha" || got[1].Name != "zeta" || got[2].Name != "b.txt" {
		t.Fatalf("%v", names(got))
	}
	if len(sortFileItems(list, false)) != 4 {
		t.Fatal("symlink not kept")
	}
}

func names(list []FileItem) []string {
	out := make([]string, 0, len(list))
	for _, f := range list {
		out = append(out, f.Name)
	}
	return out
}

func TestBuildLocalMigrateCommands(t *testing.T) {
	items := []FileItem{
		{Name: "app", Path: "/srv/app", IsDir: true},
		{Name: "a.txt", Path: "/srv/a.txt"},
		{Name: "inner", Path: "/data/inner", IsDir: true},
		{Name: "same", Path: "/data/same"},
	}
	cmd, err := buildLocalMigrateCommands(items, "/data/", "copy")
	if err != nil {
		t.Fatal(err)
	}
	if len(cmd.Lines) != 2 || len(cmd.Skipped) != 2 {
		t.Fatalf("lines=%v skipped=%v", cmd.Lines, cmd.Skipped)
	}
	if !strings.HasPrefix(cmd.Lines[0], "rm -rf '/data/app' && cp -rf '/srv/app' '/data'") {
		t.Fatal(cmd.Lines[0])
	}
	if !strings.Contains(cmd.Lines[1], "cp -f '/srv/a.txt' '/data'") {
		t.Fatal(cmd.Lines[1])
	}
	if cmd.Skipped[0].Reason != "源与目标相同" || cmd.Skipped[1].Reason != "源与目标相同" {
		t.Fatalf("%+v", cmd.Skipped)
	}
	if !strings.Contains(cmd.Command, "\n") {
		t.Fatal("command should join lines")
	}

	// 目标是源的子目录时无法生成命令
	if _, err := buildLocalMigrateCommands([]FileItem{{Name: "data", Path: "/data", IsDir: true}}, "/data/inner", "copy"); err == nil ||
		!strings.Contains(err.Error(), "不能迁移到自身") {
		t.Fatal(err)
	}

	move, err := buildLocalMigrateCommands(items[:2], "/data", "move")
	if err != nil || !strings.Contains(move.Command, "mv -f '/srv/app' '/data'") {
		t.Fatal(move.Command, err)
	}
	if _, err := buildLocalMigrateCommands(nil, "/data", "copy"); err == nil {
		t.Fatal("empty selection accepted")
	}
	if _, err := buildLocalMigrateCommands(items[:1], "/data", "copy2"); err == nil {
		t.Fatal("invalid mode accepted")
	}
	if _, err := buildLocalMigrateCommands(items[2:3], "/data", "copy"); err == nil ||
		!strings.Contains(err.Error(), "源与目标相同") {
		t.Fatal(err)
	}
}

func TestCrossServerScpCommands(t *testing.T) {
	target := ServerItem{Host: "10.0.0.2", Port: 2222, Username: "deploy", Type: "ssh"}
	push, err := buildCrossServerScpCommand(target, []string{"/srv/a b", "/srv/c"}, "/data")
	if err != nil {
		t.Fatal(err)
	}
	want := `scp -r -o StrictHostKeyChecking=no -P 2222 -- '/srv/a b' '/srv/c' deploy@10.0.0.2:'/data'`
	if push != want {
		t.Fatalf("got %q want %q", push, want)
	}
	pull, err := buildCrossServerScpPullCommand(ServerItem{Host: "10.0.0.3", Port: 22, Username: ""}, []string{"/x"}, "/dst")
	if err != nil {
		t.Fatal(err)
	}
	if pull != `mkdir -p '/dst' && scp -r -o StrictHostKeyChecking=no -- root@10.0.0.3:'/x' '/dst'` {
		t.Fatal(pull)
	}
	if _, err := buildCrossServerScpCommand(ServerItem{}, []string{"/x"}, "/dst"); err == nil {
		t.Fatal("empty host accepted")
	}
	if _, err := buildCrossServerScpCommand(target, nil, "/dst"); err == nil {
		t.Fatal("empty paths accepted")
	}
	if _, err := buildCrossServerScpPullCommand(target, []string{"/x"}, "  "); err == nil {
		t.Fatal("empty dest accepted")
	}
}

func TestHighlightSegments(t *testing.T) {
	pairs := []terminal.ReplacePair{{Search: "foo", Replace: "bar"}, {Search: "baz", Replace: ""}}
	got := highlightSegments("foo and baz", "", pairs)
	var text strings.Builder
	insert, remove := 0, 0
	for _, seg := range got {
		text.WriteString(seg.Text)
		switch seg.Style {
		case hlInsertStyle:
			insert++
		case hlRemoveStyle:
			remove++
		}
	}
	if text.String() != "bar and baz" {
		t.Fatalf("text=%q", text.String())
	}
	if insert != 1 || remove != 1 {
		t.Fatalf("insert=%d remove=%d segs=%+v", insert, remove, got)
	}
	if segs := highlightSegments("x", "x", nil); len(segs) != 1 || segs[0].Text != "x" {
		t.Fatal(segs)
	}
}

func TestConfirmSummary(t *testing.T) {
	items := make([]FileItem, 0, 10)
	for i := 0; i < 9; i++ {
		items = append(items, FileItem{Name: "f" + string(rune('0'+i)), Path: "/f"})
	}
	items = append(items, FileItem{Name: "dir", Path: "/dir", IsDir: true})
	got := confirmSummary("确定删除已选的", items)
	if !strings.Contains(got, "确定删除已选的 10 项？") || !strings.Contains(got, "9 个文件、1 个文件夹") || !strings.HasSuffix(got, "…") {
		t.Fatal(got)
	}
}

func TestComposeRelativeAndFilter(t *testing.T) {
	list := []terminal.DockerComposeFile{
		{Path: "/data/root/web/docker-compose.yml", Name: "docker-compose.yml", Dir: "/data/root/web", Status: "up", Running: 2, Total: 2},
		{Path: "/data/root/db/compose.yaml", Name: "compose.yaml", Dir: "/data/root/db", Status: "down"},
	}
	if got := filterComposeFiles(list, "DB"); len(got) != 1 || got[0].Status != "down" {
		t.Fatal(got)
	}
	if got := filterComposeFiles(list, "  "); len(got) != 2 {
		t.Fatal(got)
	}
	if got := filterComposeFiles(list, "nope"); len(got) != 0 {
		t.Fatal(got)
	}
}
