//go:build windows

package terminal

import (
	"os/exec"
	"syscall"
)

const windowsCreateNoWindow = 0x08000000

func configureWindowsProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windowsCreateNoWindow,
	}
}
