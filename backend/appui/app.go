package appui

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/dialog"
	"z-ssh-mygo/backend/internal/terminal"
	"z-ssh-mygo/backend/internal/version"
	"z-ssh-mygo/icons"
)

// GroupItem 服务器分组。
type GroupItem struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ParentID int64  `json:"parent_id"`
}

// ServerItem 服务器列表条目。
type ServerItem struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Type       string `json:"type"`
	GroupID    int64  `json:"group_id"`
	GroupName  string `json:"group_name"`
	AuthMethod string `json:"auth_method"`
	CreatedAt  string `json:"created_at"`
}

// ServerDetail 服务器完整信息（含凭据，用于编辑）。
type ServerDetail struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key"`
	AuthMethod string `json:"auth_method"`
	Type       string `json:"type"`
	GroupID    int64  `json:"group_id"`
}

// LogItem 连接日志条目。
type LogItem struct {
	ID          int64  `json:"id"`
	ServerID    int64  `json:"server_id"`
	ConnectedAt string `json:"connected_at"`
	ServerName  string `json:"server_name"`
	Host        string `json:"host"`
	Type        string `json:"type"`
	Status      string `json:"status"`
	Message     string `json:"message"`
}

// StatusItem 服务器状态。
type StatusItem struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Type      string `json:"type"`
	GroupName string `json:"group_name"`
	Status    string `json:"status"`
	Message   string `json:"message"`
}

// SettingsData 应用设置。
type SettingsData struct {
	GitRepo          string `json:"git_repo"`
	GitBranch        string `json:"git_branch"`
	GitToken         string `json:"git_token"`
	AppTheme         string `json:"app_theme"`
	DefaultEditor    string `json:"default_editor"`
	DownloadDir      string `json:"download_dir"`
	ShowGroupServers bool   `json:"show_group_servers"`
}

// App 保存原生 UI 的全部信号与状态。
type App struct {
	Client *Client
	SSH    *terminal.Manager
	win    *mygo.Window
	post   func(func())

	ActiveTab         *ui.Signal[string]
	TerminalTabs      *ui.Signal[[]*TerminalTab]
	Groups            *ui.Signal[[]GroupItem]
	Servers           *ui.Signal[[]ServerItem]
	GroupFilter       *ui.Signal[int64]
	selectedGroupPath []string
	Sidebar           *ui.Signal[float32]
	favoriteTools     *ui.Signal[[]string]
	dockerLabelFilter string
	shortcuts         *ui.Signal[serverShortcuts]
	recentFirst       *ui.Signal[bool]
	ServerSort        *ui.Signal[ui.SortOrder]
	Keyword           *ui.Signal[string]
	TypeFilter        *ui.Signal[string]
	Logs              *ui.Signal[[]LogItem]
	Statuses          *ui.Signal[[]StatusItem]
	Settings          *ui.Signal[SettingsData]
	Version           *ui.Signal[string]
	Maximized         *ui.Signal[bool]

	ServerDialog   *ui.Signal[bool]
	ServerEditing  *ui.Signal[int64]
	GroupDialog    *ui.Signal[bool]
	GroupEditing   *ui.Signal[int64]
	PrefsDialog    *ui.Signal[bool]
	SyncDialog     *ui.Signal[bool]
	AboutDialog    *ui.Signal[bool]
	UpdateDialog   *ui.Signal[bool]
	QuickCmdDialog *ui.Signal[bool]
	StatsDialog    *ui.Signal[bool]
	ImportDialog   *ui.Signal[bool]
	LogsDialog     *ui.Signal[bool]
	SyncBusy       *ui.Signal[bool]
	syncRunning    bool
	StatusDialog   *ui.Signal[bool]

	quickTarget  *TerminalTab
	statsTarget  *TerminalTab
	statsWindows map[int64]*mygo.Window

	serverModel *serverFormModel
	groupModel  *groupFormModel
	prefsModel  *prefsModel
	syncModel   *syncModel
	updateModel *updateModel
}

func NewApp(ssh *terminal.Manager) *App {
	a := &App{
		Client:         NewClient(ssh),
		SSH:            ssh,
		ActiveTab:      ui.NewSignal("main"),
		TerminalTabs:   ui.NewSignalFunc([]*TerminalTab{}, nil),
		Groups:         ui.NewSignalFunc([]GroupItem{}, nil),
		Servers:        ui.NewSignalFunc([]ServerItem{}, nil),
		GroupFilter:    ui.NewSignal(int64(0)),
		Sidebar:        ui.NewSignal(float32(280)),
		favoriteTools:  ui.NewSignalFunc([]string{}, nil),
		ServerSort:     ui.NewSignal(ui.SortOrder{}),
		Keyword:        ui.NewSignal(""),
		TypeFilter:     ui.NewSignal("all"),
		Logs:           ui.NewSignalFunc([]LogItem{}, nil),
		Statuses:       ui.NewSignalFunc([]StatusItem{}, nil),
		Settings:       ui.NewSignal(SettingsData{AppTheme: "light", GitBranch: "main"}),
		Version:        ui.NewSignal(version.Version),
		Maximized:      ui.NewSignal(false),
		ServerDialog:   ui.NewSignal(false),
		ServerEditing:  ui.NewSignal(int64(0)),
		GroupDialog:    ui.NewSignal(false),
		GroupEditing:   ui.NewSignal(int64(0)),
		PrefsDialog:    ui.NewSignal(false),
		SyncDialog:     ui.NewSignal(false),
		AboutDialog:    ui.NewSignal(false),
		UpdateDialog:   ui.NewSignal(false),
		QuickCmdDialog: ui.NewSignal(false),
		StatsDialog:    ui.NewSignal(false),
		ImportDialog:   ui.NewSignal(false),
		LogsDialog:     ui.NewSignal(false),
		SyncBusy:       ui.NewSignal(false),
		StatusDialog:   ui.NewSignal(false),
	}
	a.shortcuts = ui.NewSignalFunc(serverShortcuts{}, nil)
	a.recentFirst = ui.NewSignal(false)
	if ssh != nil {
		ssh.ConfirmHost = a.confirmHost
	}
	a.restoreLayoutAtStartup()
	return a
}

// restoreLayoutAtStartup 在创建 UI 之前应用上次保存的布局偏好。
// （在视图构建体内写信号会触发 MyGo 引擎的写入时机告警，故提前到 NewApp 中执行。）
func (a *App) restoreLayoutAtStartup() {
	var pref layoutPrefs
	b, err := os.ReadFile(filepath.Join(database.DataDir(), "mygo-layout.json"))
	if err != nil || json.Unmarshal(b, &pref) != nil {
		return
	}
	a.Sidebar.Set(max(180, min(480, pref.Width)))
	a.GroupFilter.Set(pref.GroupID)
	a.selectedGroupPath = pref.GroupPath
	a.favoriteTools.Set(pref.FavoriteTools)
	a.dockerLabelFilter = pref.DockerLabelFilter
	a.shortcuts.Set(pref.Shortcuts)
}

// schedule 在主线程执行 UI 状态更新。
func (a *App) schedule(fn func()) {
	if a.post != nil {
		a.post(fn)
	} else {
		mygo.RunOnMain(fn)
	}
}

func (a *App) postError(err error) {
	if err != nil {
		a.schedule(func() { toastError(err) })
	}
}

// startNativeReader 将 SSH PTY 输出持续送入终端屏幕缓冲区。
// 输出按帧合并后再喂入屏幕与重绘，远程目录改为低频轮询，避免高频输出拖慢主线程。
func (a *App) startNativeReader(t *TerminalTab, stream io.ReadWriteCloser) {
	sid := t.SessionID
	out := newOutputCoalescer(a.schedule, func(data []byte) {
		if t.SessionID == sid {
			t.feed(data)
		}
	})
	done := make(chan struct{})
	go a.pollTerminalDir(t, sid, t.HomePath, done)
	go func() {
		defer close(done)
		buf := make([]byte, terminalReadBufSize)
		for {
			n, err := stream.Read(buf)
			if n > 0 {
				out.push(buf[:n])
			}
			if err != nil {
				out.stop(func() {
					if t.SessionID == sid {
						t.close(a)
						t.Status.Set("disconnected")
						if err != io.EOF {
							a.retryLater(t)
						}
					}
				})
				return
			}
		}
	}()
}

// pollTerminalDir 轮询远程工作目录变化并同步到路径栏与文件面板。
func (a *App) pollTerminalDir(t *TerminalTab, sid, home string, done <-chan struct{}) {
	lastDir := home
	ticker := time.NewTicker(terminalDirPollInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			return
		case <-ticker.C:
			wd, err := a.SSH.RefreshRemoteWD(sid)
			if err != nil {
				return
			}
			if wd == "" || wd == lastDir {
				continue
			}
			lastDir = wd
			a.schedule(func() {
				if t.SessionID == sid && wd != t.Path.Peek() {
					t.Path.Set(wd)
					if t.ShowFiles.Peek() {
						t.refreshFiles(a)
					}
				}
			})
		}
	}
}

// View 返回主窗口的原生 UI 内容。
func (a *App) View() *ui.Content { return ui.View(a.view) }

func (a *App) view() {
	c := ui.Current()
	a.post = c.Post
	applyTheme(c, a.Settings.Peek().AppTheme)

	ui.Column().Style(rootCol).Children(func() {
		a.titleBar()
		ui.Column().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0))).Children(func() {
			a.tabBar()
			ui.Box().Style(s.Of(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Background(colBG))).Children(func() {
				serverManageView(a).Hidden(func() bool { return a.ActiveTab.Get() != "main" })
				ui.For(a.TerminalTabs, func(t *TerminalTab) string { return t.ID }, func(t *TerminalTab) {
					ui.Column().Style(s.Of(s.Width(s.Fill), s.Height(s.Fill), s.Padding(12), s.Gap(0))).
						Hidden(func() bool { return a.ActiveTab.Get() != t.ID }).Children(func() {
						a.terminalView(t)
					})
				})
			})
		})
	})

	a.initModels()
	a.registerDialogs()
	a.initPickers()
	a.loadInitial()
}

// titleBar 参考 AppTitleBar：34 高、白底、左侧图标+标题+版本号，右侧 44×34 控制按钮。
func (a *App) titleBar() { a.windowTitle("ZLink", "v"+a.Version.Peek()) }
func (a *App) windowTitle(title, subtitle string) {
	a.windowTitleWithIcon(nil, btnDefault, title, subtitle)
}

// windowTitleWithIcon 子窗口标题栏，glyph 非空时用与入口按钮一致的图标替代应用图标。
func (a *App) windowTitleWithIcon(glyph *ui.SVG, kind buttonKind, title, subtitle string) {
	ui.Row().Style(titleBarSt).DragWindow().OnWindowDoubleClick(func() {
		if a.win != nil {
			a.win.ToggleMaximize()
			a.Maximized.Set(a.win.IsMaximized())
		}
	}).Children(func() {
		ui.Row().Style(s.Of(s.Grow(1), s.MinWidth(0), s.Align(s.Center), s.Gap(8))).Children(func() {
			if glyph != nil {
				fg, bg := buttonColors[kind].text, buttonColors[kind].fill
				ui.Box().Style(s.Of(s.Width(16), s.Height(16), s.Shrink(0), s.Radius(4), s.Background(bg), s.Align(s.Center), s.Justify(s.Center))).Children(func() {
					drawerGlyph(glyph, 12, fg)
				})
			} else if logo, err := ui.DecodeBitmapScaled(icons.Logo, 48); err == nil {
				ui.Image(logo).Style(s.Of(s.Width(16), s.Height(16), s.Radius(4)))
			}
			ui.Text(title).Style(s.Of(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(colText), s.SingleLine(true), s.Shrink(0)))
			ui.Text(subtitle).Tooltip(subtitle).Style(s.Of(s.FontSize(11), s.TextColor(colTextMuted), s.Grow(1), s.MinWidth(0), s.SingleLine(true)))
		})
		ui.Row().Style(s.Of(s.Height(s.Fill), s.Align(s.Center), s.Shrink(0))).Children(func() {
			iconButton(wrapIcon(iconMinusSVG), 44, "最小化", func() {
				if a.win != nil {
					a.win.Minimize()
				}
			})
			iconButtonPopup(wrapIcon(iconMaximizeSVG), wrapIcon(iconRestoreSVG), a.Maximized, "最大化", func() {
				if a.win != nil {
					a.win.ToggleMaximize()
					a.Maximized.Set(a.win.IsMaximized())
				}
			})
			closeButton(func() {
				if a.win != nil {
					a.win.Close()
				}
			})
		})
	})
}

func (a *App) initPickers() {
	dialog.SetExecutablePicker(func() (string, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title: "选择编辑器",
			Filters: []mygo.FileFilter{
				{Name: "可执行文件", Extensions: []string{"exe", "cmd", "bat"}},
				{Name: "所有文件", Extensions: []string{"*"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return "", err
		}
		return paths[0], nil
	})
	dialog.SetDirectoryPicker(func() (string, error) {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:     "选择下载目录",
			Directory: true,
		})
		if err != nil || len(paths) == 0 {
			return "", err
		}
		return paths[0], nil
	})
}

// loadInitial 与参考 App.vue onMounted 流程一致。
func (a *App) loadInitial() {
	a.refreshServers()
	a.refreshGroups()
	a.checkUpdate(false)
	go func() {
		var resp struct {
			Success bool         `json:"success"`
			Data    SettingsData `json:"data"`
		}
		if err := a.Client.Get("/api/settings", &resp); err == nil {
			a.schedule(func() {
				a.Settings.Set(resp.Data)
				applyTheme(ui.Current(), resp.Data.AppTheme)
			})
			if strings.TrimSpace(resp.Data.GitRepo) != "" {
				time.Sleep(time.Second)
				a.schedule(func() {
					if !a.SyncBusy.Peek() && a.Settings.Peek() == resp.Data {
						a.runSync("pull", resp.Data, true)
					}
				})
			}
		}
	}()
}

func (a *App) refreshServers() {
	go func() {
		var list []ServerItem
		if err := a.Client.Get("/api/servers", &list); err != nil {
			a.postError(err)
			return
		}
		a.schedule(func() { a.Servers.Set(list) })
	}()
}

func (a *App) refreshGroups() {
	go func() {
		var list []GroupItem
		if err := a.Client.Get("/api/groups", &list); err != nil {
			a.postError(err)
			return
		}
		a.schedule(func() {
			a.applyGroups(list)
		})
	}()
}

func (a *App) refreshStatus() {
	go func() {
		var list []StatusItem
		if err := a.Client.Get("/api/status/", &list); err != nil {
			a.postError(err)
			return
		}
		a.schedule(func() { a.Statuses.Set(list) })
	}()
}

func (a *App) autoGitPush() {
	go func() {
		_ = a.Client.Post("/api/settings/sync", map[string]string{"action": "push"}, nil)
	}()
}

func (a *App) saveSettings(s SettingsData) error {
	if err := a.Client.Post("/api/settings", s, nil); err != nil {
		return err
	}
	a.schedule(func() {
		a.Settings.Set(s)
		applyTheme(ui.Current(), s.AppTheme)
	})

	return nil
}

func (a *App) checkUpdate(manual bool) {
	go func() {
		var resp struct{ Data updateResult }
		err := a.Client.Get("/api/update/check", &resp)
		if err != nil {
			if manual {
				a.postError(err)
			}
			return
		}
		if resp.Data.Available || manual {
			a.schedule(func() { a.updateModel.result.Set(resp.Data); a.UpdateDialog.Set(true) })
		}
	}()
}

func (a *App) runSync(action string, next SettingsData, startup bool) {
	if a.syncRunning {
		if !startup {
			toast("同步仍在进行中")
		}
		return
	}
	if strings.TrimSpace(next.GitRepo) == "" {
		toast("请填写 Git 仓库")
		return
	}
	a.syncRunning = true
	a.SyncBusy.Set(true)
	go func() {
		done := make(chan struct{})
		if startup {
			go func() {
				select {
				case <-done:
					return
				case <-time.After(8 * time.Second):
					a.schedule(func() { a.SyncBusy.Set(false) })
				}
			}()
		}
		var err error
		if !startup {
			err = a.saveSettings(next)
		}
		if err == nil {
			err = a.Client.Post("/api/settings/sync", map[string]string{"action": action}, nil)
		}
		close(done)
		a.schedule(func() {
			a.syncRunning = false
			a.SyncBusy.Set(false)
			if err != nil {
				if !startup {
					toastError(err)
				}
				return
			}
			if action == "pull" {
				a.refreshGroups()
				a.refreshServers()
			}
			if !startup {
				toast(map[string]string{"pull": "拉取成功", "push": "推送成功"}[action])
			}
		})
	}()
}

func (a *App) initModels() {
	a.serverModel = newServerFormModel()
	a.groupModel = newGroupFormModel()
	a.prefsModel = newPrefsModel()
	a.syncModel = newSyncModel()
	a.updateModel = newUpdateModel()
}

func (a *App) registerDialogs() {
	serverForm(a, a.serverModel)
	groupForm(a, a.groupModel)
	registerSettingsDialogs(a)
	registerFeatureDialogs(a)
	registerLogsDialog(a)
	registerStatusDialog(a)
}

func (a *App) openUpdateDialog() {
	a.UpdateDialog.Set(true)
	a.loadUpdateInfo()
}

func (a *App) openPrefsDialog() {
	if a.prefsModel != nil {
		a.prefsModel.fill(a)
	}
	a.PrefsDialog.Set(true)
}

func (a *App) openSyncDialog() {
	if a.syncModel != nil {
		a.syncModel.fill(a)
	}
	a.SyncDialog.Set(true)
}

func (a *App) openLogsDialog() {
	a.LogsDialog.Set(true)

}

func (a *App) openStatusDialog() {
	a.StatusDialog.Set(true)
	a.refreshStatus()
}

func (a *App) openQuickCommandDialog(t *TerminalTab) {
	a.quickTarget = t
	a.QuickCmdDialog.Set(true)
}

func (a *App) openServiceStatsDialog(t *TerminalTab) {
	if a.win == nil {
		a.statsTarget = t
		a.StatsDialog.Set(true)
		return
	}
	if a.statsWindows == nil {
		a.statsWindows = map[int64]*mygo.Window{}
		a.win.OnClosed(func() {
			for _, w := range a.statsWindows {
				w.Close()
			}
		})
	}
	if w := a.statsWindows[t.ServerID]; w != nil && !w.IsDestroyed() {
		if w.IsMinimized() {
			w.Restore()
		}
		w.Focus()
		return
	}
	child := &App{Client: a.Client, Maximized: ui.NewSignal(false), statsTarget: t, Settings: ui.NewSignal(a.Settings.Peek())}
	w := mygo.NewWindow(mygo.WindowOptions{Title: "服务统计 · " + t.ServerName, Width: statsWindowWidth, Height: statsWindowHeight, Frameless: true, MinWidth: 820, MinHeight: 480, Content: ui.View(child.statsView)})
	child.SetWindow(w)
	a.statsWindows[t.ServerID] = w
	w.OnClosed(func() {
		if a.statsWindows[t.ServerID] == w {
			delete(a.statsWindows, t.ServerID)
		}
	})
}

func (a *App) SetWindow(win *mygo.Window) {
	a.win = win
	win.OnResize(func() { a.Maximized.Set(win.IsMaximized()) })
}

func (a *App) currentServerName(id int64) string {
	for _, srv := range a.Servers.Peek() {
		if srv.ID == id {
			return srv.Name
		}
	}
	return strconv.FormatInt(id, 10)
}
