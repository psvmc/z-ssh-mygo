package connection

import (
	"fmt"
	"os/exec"
	"runtime"

	"z-ssh-mygo/backend/internal/connlog"
	"z-ssh-mygo/backend/internal/models"
)

// LaunchSSH 使用系统 SSH 客户端连接
func LaunchSSH(s models.Server) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		// start 第一个参数为窗口标题，须留空，否则会把 "ssh" 当成标题导致命令异常
		cmd = exec.Command("cmd", "/c", "start", "", "ssh",
			"-p", fmt.Sprintf("%d", s.Port),
			fmt.Sprintf("%s@%s", s.Username, s.Host))
	} else {
		cmd = exec.Command("x-terminal-emulator", "-e",
			fmt.Sprintf("ssh %s@%s -p %d", s.Username, s.Host, s.Port))
	}
	addr := fmt.Sprintf("%s:%d", s.Host, s.Port)
	if err := cmd.Start(); err != nil {
		connlog.Add(s.ID, s.Name, addr, "ssh", "failed", err.Error())
		return err
	}
	connlog.Add(s.ID, s.Name, addr, "ssh", "success", "系统SSH客户端已启动")
	return nil
}
