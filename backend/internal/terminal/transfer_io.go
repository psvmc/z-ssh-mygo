package terminal

import (
	"io"
	"sync"
)

const sftpCopyBufferSize = 512 * 1024

var sftpCopyBufPool = sync.Pool{
	New: func() any {
		buf := make([]byte, sftpCopyBufferSize)
		return &buf
	},
}

func copySFTP(dst io.Writer, src io.Reader) (int64, error) {
	bufPtr := sftpCopyBufPool.Get().(*[]byte)
	defer sftpCopyBufPool.Put(bufPtr)
	return io.CopyBuffer(dst, src, *bufPtr)
}
