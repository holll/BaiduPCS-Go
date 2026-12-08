package cachepool

import (
	"sync"
	"sync/atomic"
)

const defaultSyncPoolSize = 64 * 1024

// SyncPool is the legacy shared byte-slice pool. Use Get and Put to borrow and
// return []byte values.
//
// Deprecated: Prefer a pool with a fixed buffer size owned by the caller.
var SyncPool legacySyncPool

type legacySyncPool struct {
	size atomic.Int64
	pool sync.Pool
}

func (p *legacySyncPool) bufferSize() int {
	if size := p.size.Load(); size != 0 {
		return int(size)
	}
	return defaultSyncPoolSize
}

func (p *legacySyncPool) Get() any {
	size := p.bufferSize()
	value := p.pool.Get()
	if buf, ok := value.([]byte); ok && len(buf) == size {
		return value
	}
	return make([]byte, size)
}

func (p *legacySyncPool) Put(value any) {
	if buf, ok := value.([]byte); ok && len(buf) == p.bufferSize() {
		p.pool.Put(buf)
	}
}

// SetSyncPoolSize changes the legacy pool size for subsequent borrowers.
// Outstanding buffers are unaffected; non-positive sizes are ignored.
//
// Deprecated: Prefer a pool with a fixed buffer size owned by the caller.
func SetSyncPoolSize(size int) {
	if size > 0 {
		SyncPool.size.Store(int64(size))
	}
}
