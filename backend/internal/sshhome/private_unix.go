//go:build !windows

package sshhome

import "os"

func createPrivateKey(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
}
