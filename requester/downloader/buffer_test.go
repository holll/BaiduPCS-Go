package downloader

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/qjfoidnh/BaiduPCS-Go/pcsutil/cachepool"
	"github.com/qjfoidnh/BaiduPCS-Go/requester"
)

type measuringWriterAt struct {
	data     []byte
	maxWrite int
}

func (w *measuringWriterAt) WriteAt(p []byte, off int64) (int, error) {
	w.maxWrite = max(w.maxWrite, len(p))
	return copy(w.data[off:], p), nil
}

func TestSelectCacheSize(t *testing.T) {
	for _, tc := range []struct {
		requested int
		blockSize int64
		want      int
	}{
		{0, -1, CacheSize},
		{-1, 512, 512},
		{2048, 4096, 2048},
		{4096, 2048, 2048},
	} {
		if got := new(Downloader).SelectCacheSize(tc.requested, tc.blockSize); got != tc.want {
			t.Errorf("SelectCacheSize(%d, %d) = %d, want %d", tc.requested, tc.blockSize, got, tc.want)
		}
	}
}

func TestDownloadBufferSizeIsolated(t *testing.T) {
	content := bytes.Repeat([]byte("transfer content\n"), 4096)
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "fixture", time.Time{}, bytes.NewReader(content))
	}))
	srv.Start()

	newDownload := func(size int) (*Downloader, *measuringWriterAt) {
		w := &measuringWriterAt{data: make([]byte, len(content))}
		d := NewDownloader(srv.URL, w, &Config{CacheSize: size, MaxParallel: 1})
		d.SetFileContentLength(int64(len(content)))
		client := requester.NewHTTPClient()
		client.SetTimeout(5 * time.Second)
		d.SetClient(client)
		return d, w
	}

	const small, large = 2048, 16384
	d1, w1 := newDownload(small)
	d2, w2 := newDownload(large)
	// Start the first worker only after both downloaders have selected a size.
	firstReady, secondReady := make(chan struct{}), make(chan struct{})
	d1.OnExecute(func() {
		close(firstReady)
		select {
		case <-secondReady:
		case <-t.Context().Done():
		}
	})
	d2.OnExecute(func() { close(secondReady) })
	firstDone := make(chan error, 1)
	go func() { firstDone <- d1.Execute() }()
	select {
	case <-firstReady:
	case err := <-firstDone:
		t.Fatalf("first download exited before starting: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("first download did not start")
	}
	if err := d2.Execute(); err != nil {
		t.Fatalf("second download: %v", err)
	}
	select {
	case err := <-firstDone:
		if err != nil {
			t.Fatalf("first download: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("first download did not finish")
	}

	for i, tc := range []struct {
		w    *measuringWriterAt
		size int
	}{{w1, small}, {w2, large}} {
		if tc.w.maxWrite != tc.size {
			t.Errorf("download %d maximum write = %d, want %d", i+1, tc.w.maxWrite, tc.size)
		}
		if !bytes.Equal(tc.w.data, content) {
			t.Errorf("download %d contents differ", i+1)
		}
	}
}

func BenchmarkDownloadBufferReuse(b *testing.B) {
	b.Run("legacy", func(b *testing.B) {
		previous := len(cachepool.SyncPool.Get().([]byte))
		b.Cleanup(func() { cachepool.SetSyncPoolSize(previous) })
		cachepool.SetSyncPoolSize(CacheSize)
		b.ReportAllocs()
		for b.Loop() {
			buf := cachepool.SyncPool.Get().([]byte)
			buf[0] = 1
			cachepool.SyncPool.Put(buf)
		}
	})
	b.Run("per-task", func(b *testing.B) {
		pool := newDownloadBufferPool(CacheSize)
		b.ReportAllocs()
		for b.Loop() {
			buf := pool.Get().(*[]byte)
			(*buf)[0] = 1
			pool.Put(buf)
		}
	})
}
