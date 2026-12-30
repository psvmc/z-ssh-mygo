//go:build !windows

package update

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func detachProcess(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	// 独立 session，避免主进程退出后助手被一起终止。
	cmd.SysProcAttr.Setsid = true
}

func waitProcessExit(pid int, timeout time.Duration) {
	if pid <= 0 {
		return
	}
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if err := syscall.Kill(pid, 0); err != nil {
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// installPlatform 按平台应用更新：Linux 解压 tar.gz 覆盖安装目录，macOS 挂载 dmg 并替换 .app。
// 返回安装后的程序路径。
func installPlatform(plan installPlan) (string, error) {
	artifact := strings.ToLower(plan.artifact)
	switch {
	case strings.HasSuffix(artifact, ".tar.gz"):
		if err := installLinuxTarGz(plan.artifact, plan.installDir); err != nil {
			return "", err
		}
		exe := plan.exe
		if exe == "" {
			exe = filepath.Join(plan.installDir, "zlink")
		}
		if !fileExists(exe) {
			return "", fmt.Errorf("安装完成后未找到程序: %s", exe)
		}
		return exe, nil
	case strings.HasSuffix(artifact, ".dmg"):
		if err := installMacDMG(plan.artifact, plan.installDir); err != nil {
			return "", err
		}
		exe := plan.exe
		if exe == "" {
			return "", fmt.Errorf("未找到安装后的应用")
		}
		if !fileExists(exe) {
			return "", fmt.Errorf("安装完成后未找到程序: %s", exe)
		}
		return exe, nil
	case strings.HasSuffix(artifact, ".deb"):
		if out, err := exec.Command("dpkg", "-i", plan.artifact).CombinedOutput(); err != nil {
			return "", fmt.Errorf("dpkg 安装失败: %w (%s)", err, strings.TrimSpace(string(out)))
		}
		return plan.exe, nil
	}
	return "", fmt.Errorf("不支持的更新包格式: %s", plan.artifact)
}

func installLinuxTarGz(artifact, installDir string) error {
	tmp, err := os.MkdirTemp("", "zlink-extract-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if out, err := exec.Command("tar", "-xzf", artifact, "-C", tmp).CombinedOutput(); err != nil {
		return fmt.Errorf("解压更新包失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	// 兼容包内单层目录结构。
	src := tmp
	entries, _ := os.ReadDir(tmp)
	if len(entries) == 1 && entries[0].IsDir() {
		src = filepath.Join(tmp, entries[0].Name())
	}
	return copyDirOver(src, installDir)
}

func installMacDMG(artifact, bundlePath string) error {
	mount, err := os.MkdirTemp("", "zlink-dmg-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(mount)
	if out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-quiet", "-mountpoint", mount, artifact).CombinedOutput(); err != nil {
		return fmt.Errorf("挂载更新包失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	defer exec.Command("hdiutil", "detach", "-quiet", mount).Run()
	entries, err := os.ReadDir(mount)
	if err != nil {
		return err
	}
	var app string
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".app") {
			app = filepath.Join(mount, e.Name())
			break
		}
	}
	if app == "" {
		return fmt.Errorf("更新包中未找到 .app")
	}
	dest := bundlePath
	if strings.HasSuffix(dest, ".app") {
		// 安装到当前应用所在目录，保留用户的安装位置。
		dest = filepath.Join(filepath.Dir(dest), filepath.Base(app))
	} else if dest == "" {
		dest = filepath.Join("/Applications", filepath.Base(app))
	} else {
		dest = filepath.Join(dest, filepath.Base(app))
	}
	old := dest + ".old"
	_ = os.RemoveAll(old)
	if fileExists(dest) {
		if err := os.Rename(dest, old); err != nil {
			return fmt.Errorf("替换旧版本失败: %w", err)
		}
	}
	if out, err := exec.Command("ditto", app, dest).CombinedOutput(); err != nil {
		// 恢复旧版本。
		_ = os.RemoveAll(dest)
		_ = os.Rename(old, dest)
		return fmt.Errorf("安装应用失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	_ = os.RemoveAll(old)
	return nil
}

// copyDirOver 将 src 下的文件覆盖复制到 dst，保留可执行权限。
func copyDirOver(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode().Perm())
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		tmp := target + ".tmp"
		_ = os.Remove(tmp)
		if err := copyFileMode(path, tmp, info.Mode().Perm()); err != nil {
			return err
		}
		return os.Rename(tmp, target)
	})
}

// launchInstalled 重新启动安装后的可执行文件。
func launchInstalled(exe string) {
	if exe == "" || !fileExists(exe) {
		return
	}
	cmd := exec.Command(exe)
	cmd.Dir = filepath.Dir(exe)
	cmd.Env = cleanEnv()
	detachProcess(cmd)
	_ = cmd.Start()
}
