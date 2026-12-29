//go:build !windows

package connection

func screenSize() (int, int) {
	return 0, 0
}
