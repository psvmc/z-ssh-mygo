//go:build !windows

package connection

import "os/exec"

func hideCmdWindow(cmd *exec.Cmd) {}
