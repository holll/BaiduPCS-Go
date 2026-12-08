package pcsupload

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs"
	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs/pcserror"
	"github.com/qjfoidnh/BaiduPCS-Go/requester/uploader"
)

func TestTmpFileCancelsHTTPRequest(t *testing.T) {
	requested, canceled := make(chan struct{}), make(chan struct{})
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Errorf("read upload request: %v", err)
			return
		}
		close(requested)
		select {
		case <-r.Context().Done():
			close(canceled)
		case <-t.Context().Done():
		}
	}))
	srv.Start()
	pcs := baidupcs.NewPCS(1, "")
	pcs.SetPCSAddr(srv.Listener.Addr().String())
	pu := NewPCSUpload(pcs, "/fixture")

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := pu.TmpFile(ctx, "id", "/fixture", 0, 0, EmptyReaderLen64{})
		done <- err
	}()
	select {
	case <-requested:
		cancel()
	case err := <-done:
		t.Fatalf("TmpFile returned before cancellation: %v", err)
	case <-ctx.Done():
		t.Fatal("upload request did not reach the server")
	}

	select {
	case err := <-done:
		if pcsErr, ok := errors.AsType[pcserror.Error](err); !ok || !errors.Is(pcsErr.GetError(), context.Canceled) {
			t.Fatalf("TmpFile returned %v, want an error wrapping context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("TmpFile did not return after cancellation")
	}
	select {
	case <-canceled:
	case <-time.After(5 * time.Second):
		t.Fatal("canceling TmpFile left the HTTP request running")
	}
}

type uploadFixture struct{ *strings.Reader }

func (f uploadFixture) Len() int64 { return f.Size() }

func TestTmpFilePostsMultipart(t *testing.T) {
	const content, checksum = "fixture contents", "fixture-checksum"
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Query().Get("uploadid") != "id" || r.ContentLength <= int64(len(content)) {
			t.Errorf("unexpected upload request: %s %s, length %d", r.Method, r.URL, r.ContentLength)
		}
		mr, err := r.MultipartReader()
		if err != nil {
			t.Errorf("parse multipart request: %v", err)
			return
		}
		part, err := mr.NextPart()
		if err != nil {
			t.Errorf("read multipart part: %v", err)
			return
		}
		got, err := io.ReadAll(part)
		if part.FormName() != "uploadedfile" || string(got) != content || err != nil {
			t.Errorf("upload part %q = %q, %v", part.FormName(), got, err)
		}
		_, _ = io.WriteString(w, `{"md5":"`+checksum+`"}`)
	}))
	srv.Start()
	pcs := baidupcs.NewPCS(1, "")
	pcs.SetPCSAddr(srv.Listener.Addr().String())
	pu := NewPCSUpload(pcs, "/fixture")

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	got, err := pu.TmpFile(ctx, "id", "/fixture", 0, 0, uploadFixture{strings.NewReader(content)})
	if got != checksum || err != nil {
		t.Fatalf("TmpFile returned (%q, %v), want (%q, nil)", got, err, checksum)
	}
}

func TestTmpFileReportsTerminalHTTPError(t *testing.T) {
	srv := httptest.NewTestServer(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"error_code":31045,"error_msg":"fixture"}`)
	}))
	srv.Start()
	pcs := baidupcs.NewPCS(1, "")
	pcs.SetPCSAddr(srv.Listener.Addr().String())
	pu := NewPCSUpload(pcs, "/fixture")

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	_, err := pu.TmpFile(ctx, "id", "/fixture", 0, 0, EmptyReaderLen64{})
	if multiErr, ok := errors.AsType[*uploader.MultiError](err); !ok || !multiErr.Terminated || multiErr.Err == nil {
		t.Fatalf("TmpFile returned %v, want a terminal upload error", err)
	}
}
