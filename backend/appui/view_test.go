package appui

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/group"
	"z-ssh-mygo/backend/internal/quickcmd"
	"z-ssh-mygo/backend/internal/settings"
	"z-ssh-mygo/backend/internal/terminal"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	t.Setenv("ZLINK_DATA_DIR", t.TempDir())
	if err := database.Init(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })
	if err := group.EnsureDefault(); err != nil {
		t.Fatal(err)
	}
	if err := settings.Init(); err != nil {
		t.Fatal(err)
	}
	if err := quickcmd.Init(); err != nil {
		t.Fatal(err)
	}
	return NewApp(terminal.NewManager())
}

func TestMainViewBuilds(t *testing.T) {
	app := newTestApp(t)
	tester := ui.NewTester(app.view, 1280, 720)
	if tester == nil {
		t.Fatal("NewTester returned nil")
	}
	app.ActiveTab.Set("main")
	tester.Frame()
}

func TestDialogsOpen(t *testing.T) {
	app := newTestApp(t)
	tester := ui.NewTester(app.view, 1280, 720)
	if tester == nil {
		t.Fatal("NewTester returned nil")
	}
	cases := []struct {
		name string
		open func()
	}{
		{"server", func() { app.openServerDialog(0) }},
		{"group", func() { app.openGroupDialog(0) }},
		{"prefs", func() { app.PrefsDialog.Set(true) }},
		{"sync", func() { app.SyncDialog.Set(true) }},
		{"about", func() { app.AboutDialog.Set(true) }},
		{"update", func() { app.UpdateDialog.Set(true) }},
		{"import", func() { app.ImportDialog.Set(true) }},
		{"logs", func() { app.openLogsDialog() }},
		{"status", func() { app.openStatusDialog() }},
	}
	for _, c := range cases {
		c.open()
		tester.Frame()
	}
}

func TestServerDialogOpens(t *testing.T) {
	app := newTestApp(t)
	tester := ui.NewTester(app.view, 1280, 720)
	app.openServerDialog(0)
	tester.Frame()
	app.ServerDialog.Set(false)
	tester.Frame()
	app.openGroupDialog(0)
	tester.Frame()
}

func TestDialogModelsPrefill(t *testing.T) {
	app := newTestApp(t)
	app.Settings.Set(SettingsData{AppTheme: "dark", DefaultEditor: "code", DownloadDir: "/tmp/d", GitRepo: "r", GitBranch: "main", GitToken: "t"})
	app.initModels()
	app.prefsModel.fill(app)
	if app.prefsModel.theme.Peek() != 1 || app.prefsModel.editor.Peek() != "code" {
		t.Fatalf("prefs fill wrong: %+v", app.prefsModel)
	}
	app.syncModel.fill(app)
	if app.syncModel.repo.Peek() != "r" || app.syncModel.token.Peek() != "t" {
		t.Fatalf("sync fill wrong")
	}
	app.openServerDialog(0)
	if app.serverModel.port.Peek() != "22" || app.serverModel.serverType.Peek() != "ssh" {
		t.Fatalf("server defaults wrong")
	}
}
