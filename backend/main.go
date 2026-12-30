package main

import (
	"fmt"
	"log"
	"os"
	"time"

	"github.com/egoist/mygo"

	"z-ssh-mygo/backend/appui"
	"z-ssh-mygo/backend/internal/database"
	"z-ssh-mygo/backend/internal/group"
	"z-ssh-mygo/backend/internal/quickcmd"
	"z-ssh-mygo/backend/internal/settings"
	"z-ssh-mygo/backend/internal/terminal"
	"z-ssh-mygo/backend/internal/update"
	"z-ssh-mygo/backend/internal/version"
)

func main() {
	if update.MaybeRunHelper() {
		return
	}
	if err := database.Init(); err != nil {
		log.Fatalf("数据库初始化失败: %v", err)
	}
	defer database.Close()

	if err := group.EnsureDefault(); err != nil {
		log.Fatalf("分组初始化失败: %v", err)
	}
	if err := settings.Init(); err != nil {
		log.Fatalf("设置初始化失败: %v", err)
	}
	if err := quickcmd.Init(); err != nil {
		log.Fatalf("快捷命令初始化失败: %v", err)
	}

	mgr := terminal.NewManager()
	appui.BindTerminalIO(mgr.SendNativeInput, mgr.ResizeNative)
	uiApp := appui.NewApp(mgr)

	mygo.App.SetName("ZLink")
	mygo.App.SetVersion(version.Version)
	mygo.App.WhenReady(func() {
		win := mygo.NewWindow(mygo.WindowOptions{
			Title:     fmt.Sprintf("ZLink v%s", version.Version),
			Frameless: true,
			Width:     1280,
			Height:    720,
			MinWidth:  900,
			MinHeight: 560,
			Content:   uiApp.View(),
		})
		uiApp.SetWindow(win)
		if out := os.Getenv("ZLINK_SHOT"); out != "" {
			go func() {
				time.Sleep(1800 * time.Millisecond)
				png, err := win.CapturePage()
				if err != nil {
					log.Printf("capture failed: %v", err)
					return
				}
				_ = os.WriteFile(out, png, 0o644)
				mygo.App.Quit()
			}()
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatalf("应用运行失败: %v", err)
	}
}
