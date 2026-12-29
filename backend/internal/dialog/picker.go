package dialog

import "fmt"

var (
	pickExecutable func() (string, error)
	pickDirectory  func() (string, error)
)

// SetExecutablePicker 由 main 注入 MyGo 原生文件选择（可执行文件完整路径）
func SetExecutablePicker(fn func() (string, error)) {
	pickExecutable = fn
}

// SetDirectoryPicker 由 main 注入 MyGo 原生目录选择
func SetDirectoryPicker(fn func() (string, error)) {
	pickDirectory = fn
}

// PickExecutable 打开系统文件对话框选择可执行文件
func PickExecutable() (string, error) {
	if pickExecutable == nil {
		return "", fmt.Errorf("原生文件选择不可用")
	}
	return pickExecutable()
}

// PickDirectory 打开系统目录选择对话框
func PickDirectory() (string, error) {
	if pickDirectory == nil {
		return "", fmt.Errorf("原生目录选择不可用")
	}
	return pickDirectory()
}
