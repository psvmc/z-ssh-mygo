//go:build !windows

package terminal

import "os/exec"

func configureWindowsProcess(cmd *exec.Cmd) {}
