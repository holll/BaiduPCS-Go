package downloader

import "sync"

// newDownloadBufferPool returns a fixed-size pool for one download. Pooling
// pointers avoids boxing a new slice header every time a worker returns a buffer.
func newDownloadBufferPool(size int) *sync.Pool {
	return &sync.Pool{New: func() any {
		buf := make([]byte, size)
		return &buf
	}}
}
