package downloader

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qjfoidnh/BaiduPCS-Go/requester"
)

func TestRandomNumber(t *testing.T) {
	for range 10 {
		if n := RandomNumber(0, 5); n < 0 || n >= 5 {
			t.Fatalf("RandomNumber(0, 5) = %d", n)
		}
	}
}

func TestDownload(t *testing.T) {
	const content = "local download fixture"
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeContent(w, r, "fixture.txt", time.Time{}, strings.NewReader(content))
	}))
	srv.Start()

	file, err := os.Create(filepath.Join(t.TempDir(), "download.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	d := NewDownloader(srv.URL, file, NewConfig())
	d.SetFileContentLength(int64(len(content)))
	client := requester.NewHTTPClient()
	client.SetTimeout(5 * time.Second)
	d.SetClient(client)
	if err := d.Execute(); err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != content {
		t.Errorf("downloaded %q, want %q", got, content)
	}
}

func newSlice() [][]byte {
	s := make([][]byte, 20)
	s[0] = []byte("kjashdfiuqwheirhwuq")
	s[9] = []byte("kjashdfiuqwheirhwuq")
	return s
}

func rangeSlice(f func(key int, by []byte) bool) {
	s := newSlice()
	for k := range s {
		if s[k] == nil {
			continue
		}
		if !f(k, s[k]) {
			break
		}
	}
}

func BenchmarkRange1(b *testing.B) {
	for b.Loop() {
		var a = 0
		rangeSlice(func(key int, s []byte) bool {
			a++
			return true
		})
	}
}

func BenchmarkRange2(b *testing.B) {
	for b.Loop() {
		s := newSlice()
		a := 0
		for k := range s {
			if s[k] == nil {
				continue
			}
			a++
		}
	}
}
