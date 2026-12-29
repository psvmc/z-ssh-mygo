//go:build windows

package connection

import (
	"os/exec"
	"syscall"
)

const windowsCreateNoWindow = 0x08000000

func hideCmdWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windowsCreateNoWindow,
	}
}
