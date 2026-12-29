//go:build windows

package connection

import "syscall"

func screenSize() (int, int) {
	user32 := syscall.NewLazyDLL("user32.dll")
	proc := user32.NewProc("GetSystemMetrics")
	w, _, _ := proc.Call(0)
	h, _, _ := proc.Call(1)
	return int(w), int(h)
}
