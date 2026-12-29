//go:build !windows

package settings

import "os/exec"

func hideCmdWindow(cmd *exec.Cmd) {}
