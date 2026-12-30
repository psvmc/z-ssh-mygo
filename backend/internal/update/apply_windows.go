//go:build windows

package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func detachProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	const (
		createNewProcessGroup = 0x00000200
		detachedProcess       = 0x00000008
	)
	cmd.SysProcAttr.CreationFlags |= createNewProcessGroup | detachedProcess
	cmd.SysProcAttr.HideWindow = true
}

func waitProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	handle, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return
	}
	defer windows.CloseHandle(handle)
	ms := uint32(timeout / time.Millisecond)
	_, _ = windows.WaitForSingleObject(handle, ms)
}

// installPlatform 静默运行 NSIS 安装包到原安装目录，返回安装后的程序路径。
func installPlatform(plan installPlan) (string, error) {
	ext := strings.ToLower(filepath.Ext(plan.artifact))
	if ext != ".exe" {
		return "", fmt.Errorf("不支持的更新包格式: %s", plan.artifact)
	}
	abs, err := filepath.Abs(plan.artifact)
	if err != nil {
		return "", err
	}
	installDir := strings.TrimRight(filepath.Clean(plan.installDir), `\`)
	// NSIS: /S 静默安装，/D= 必须是最后一个参数且不能带引号。
	args := "/S /D=" + installDir
	if err := runInstaller(abs, args); err != nil {
		return "", err
	}
	exe := plan.exe
	if exe == "" {
		exe = filepath.Join(installDir, "ZLink.exe")
	}
	if !fileExists(exe) {
		return "", fmt.Errorf("安装完成后未找到程序: %s", exe)
	}
	return exe, nil
}

// runInstaller 直接启动静默安装程序并等待其结束。
// NSIS 要求 /D= 参数不带引号，因此用 CmdLine 自行拼装命令行。
func runInstaller(installerPath, args string) error {
	cmd := exec.Command(installerPath)
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.CmdLine = `"` + installerPath + `"` + " " + args
	cmd.SysProcAttr.HideWindow = true
	cmd.Dir = filepath.Dir(installerPath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动安装程序失败: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("安装程序执行失败: %w", err)
		}
		return nil
	case <-time.After(120 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return fmt.Errorf("安装程序执行超时")
	}
}

// launchInstalled 重新启动安装后的 ZLink.exe。
// 不能用 HideWindow / STARTF_USESHOWWINDOW=SW_HIDE 启动，否则新进程首次
// ShowWindow 会继承隐藏状态，主窗口永远不会显示（看起来像没有重启）。
func launchInstalled(exe string) {
	if exe == "" || !fileExists(exe) {
		return
	}
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = cleanEnv()
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	const (
		createNewProcessGroup = 0x00000200
		detachedProcess       = 0x00000008
	)
	cmd.SysProcAttr.CreationFlags |= createNewProcessGroup | detachedProcess
	// 显式让新进程以正常显示状态启动。
	cmd.SysProcAttr.HideWindow = false
	_ = cmd.Start()
}

var _ = os.Executable
