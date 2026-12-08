package cachepool_test

import (
	"sync"
	"testing"

	"github.com/qjfoidnh/BaiduPCS-Go/pcsutil/cachepool"
)

func TestSyncPoolResize(t *testing.T) {
	previous := len(cachepool.SyncPool.Get().([]byte))
	t.Cleanup(func() { cachepool.SetSyncPoolSize(previous) })

	cachepool.SetSyncPoolSize(4096)
	old := cachepool.SyncPool.Get().([]byte)
	cachepool.SyncPool.Put(make([]byte, 4096))

	cachepool.SetSyncPoolSize(2048)
	cachepool.SyncPool.Put(old)
	cachepool.SetSyncPoolSize(0)
	for range 10 {
		buf := cachepool.SyncPool.Get().([]byte)
		if len(buf) != 2048 {
			t.Fatalf("borrowed a %d-byte buffer after resizing to 2048", len(buf))
		}
		cachepool.SyncPool.Put(buf)
	}
}

func TestSyncPoolConcurrentResize(t *testing.T) {
	previous := len(cachepool.SyncPool.Get().([]byte))
	t.Cleanup(func() { cachepool.SetSyncPoolSize(previous) })

	const small, large = 1024, 8192
	cachepool.SetSyncPoolSize(small)
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 200 {
				buf := cachepool.SyncPool.Get().([]byte)
				if len(buf) != small && len(buf) != large {
					t.Errorf("unexpected buffer size: %d", len(buf))
					return
				}
				buf[0] = 'x'
				cachepool.SyncPool.Put(buf)
			}
		})
	}
	wg.Go(func() {
		for range 200 {
			cachepool.SetSyncPoolSize(large)
			cachepool.SetSyncPoolSize(small)
		}
	})
	wg.Wait()
}
