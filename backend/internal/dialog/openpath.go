package dialog

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// OpenInFileManager 在系统文件管理器中打开路径；若为文件则打开所在目录（Windows 下会选中该文件）
func OpenInFileManager(path string) error {
	if path == "" {
		return fmt.Errorf("路径不能为空")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("无效路径: %w", err)
	}
	abs = filepath.Clean(abs)
	info, err := os.Stat(abs)
	if err != nil {
		return fmt.Errorf("路径不存在: %w", err)
	}

	switch runtime.GOOS {
	case "windows":
		return openWindowsInExplorer(abs, info.IsDir())
	case "darwin":
		if info.IsDir() {
			return exec.Command("open", abs).Start()
		}
		return exec.Command("open", "-R", abs).Start()
	default:
		target := abs
		if !info.IsDir() {
			target = filepath.Dir(abs)
		}
		return exec.Command("xdg-open", target).Start()
	}
}

func openWindowsInExplorer(abs string, isDir bool) error {
	if isDir {
		// 目录：直接打开；失败时用 start 兜底
		if err := exec.Command("explorer.exe", abs).Start(); err == nil {
			return nil
		}
		return exec.Command("cmd", "/c", "start", "", "explorer", abs).Start()
	}
	// 文件：选中该文件
	arg := "/select," + abs
	if err := exec.Command("explorer.exe", arg).Start(); err == nil {
		return nil
	}
	dir := filepath.Dir(abs)
	return exec.Command("explorer.exe", dir).Start()
}
