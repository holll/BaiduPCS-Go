package uploader

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"runtime"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs/pcserror"
	"github.com/qjfoidnh/BaiduPCS-Go/requester/rio"
	"github.com/qjfoidnh/BaiduPCS-Go/requester/rio/speeds"
)

type stubUpload struct {
	tmp    func(context.Context, string, string, int, int64, rio.ReaderLen64) (string, error)
	create func(string, string, string, int64, map[int]string) error
}

func (*stubUpload) Precreate() (string, pcserror.Error) { return "origin", nil }

func (s *stubUpload) TmpFile(ctx context.Context, id, path string, seq int, offset int64, body rio.ReaderLen64) (string, error) {
	return s.tmp(ctx, id, path, seq, offset, body)
}

func (s *stubUpload) CreateSuperFile(host, policy, id string, size int64, sums map[int]string) error {
	return s.create(host, policy, id, size, sums)
}

type sizedReaderAt struct {
	io.ReaderAt
	size int64
}

func (r sizedReaderAt) Len() int64 { return r.size }

func TestUploadResumeAndRetryRejectLateBody(t *testing.T) {
	const contents = "abcdefghijkl"
	file := sizedReaderAt{bytes.NewReader([]byte(contents)), int64(len(contents))}
	impl := new(stubUpload)
	muer := NewMultiUploader(impl, file, &MultiUploaderConfig{Parallel: 2, BlockSize: 4, Policy: "test"}, "/target")
	muer.SetInstanceState(&InstanceState{Uploadid: "resume-id", BlockList: SplitBlock(file.Len(), 4)})
	muer.instanceState.BlockList[0].CheckSum = "persisted"
	var firstBody rio.ReaderLen64
	attempts := 0 // guarded by the sequential attempts for this block
	expected := map[int]string{0: "persisted", 1: "sum1", 2: "sum2"}
	impl.tmp = func(_ context.Context, id, path string, seq int, offset int64, body rio.ReaderLen64) (string, error) {
		if id != "resume-id" || path != "/target" || seq < 1 || seq > 2 || offset != int64(seq*4) || body.Len() != 4 {
			return "", &MultiError{Terminated: true, Err: fmt.Errorf("unexpected upload metadata: %s, %s, %d, %d, len=%d", id, path, seq, offset, body.Len())}
		}
		if seq == 1 {
			attempts++
			if attempts == 1 {
				firstBody = body
				var first [1]byte
				if _, err := io.ReadFull(body, first[:]); err != nil || first[0] != 'e' {
					return "", &MultiError{Terminated: true, Err: fmt.Errorf("first attempt prefix = %q, %v", first, err)}
				}
				return "", errors.New("retry this block")
			}
			var old [1]byte
			if _, err := firstBody.Read(old[:]); !errors.Is(err, io.ErrClosedPipe) {
				t.Errorf("late old request Read = %v, want ErrClosedPipe", err)
			}
		}
		data, err := io.ReadAll(body)
		if err != nil || string(data) != contents[offset:offset+4] {
			return "", &MultiError{Terminated: true, Err: fmt.Errorf("block %d = %q, %v", seq, data, err)}
		}
		return expected[seq], nil
	}
	impl.create = func(host, policy, id string, size int64, sums map[int]string) error {
		if host != "origin" || policy != "test" || id != "resume-id" || size != file.Len() || !maps.Equal(sums, expected) {
			return fmt.Errorf("merge got %s, %s, %s, %d, %v", host, policy, id, size, sums)
		}
		return nil
	}

	muer.lazyInit()
	muer.workers = muer.getWorkerListByInstanceState(muer.instanceState)
	if n := muer.workers.Readed(); n != 4 {
		t.Fatalf("precompleted progress = %d, want 4", n)
	}
	for _, worker := range muer.workers {
		if worker.splitUnit.buffer != nil {
			t.Fatalf("queued block %d already holds a buffer", worker.id)
		}
	}
	// Progress and the resume snapshot are observed while blocks are uploaded.
	var wg sync.WaitGroup
	stop := make(chan struct{})
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
				_ = muer.workers.Readed()
				_ = muer.InstanceState()
				runtime.Gosched()
			}
		}
	})
	err := muer.upload()
	close(stop)
	wg.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if attempts != 2 || muer.workers.Readed() != file.Len() {
		t.Fatalf("attempts = %d, total read = %d", attempts, muer.workers.Readed())
	}
	for i, saved := range muer.InstanceState().BlockList {
		if saved.CheckSum != expected[saved.ID] || muer.workers[i].splitUnit.buffer != nil {
			t.Fatalf("invalid completed block %d: checksum = %q, buffer = %t", saved.ID, saved.CheckSum, muer.workers[i].splitUnit.buffer != nil)
		}
	}
}

type gatedReaderAt struct {
	io.ReaderAt
	entered chan struct{}
	release chan struct{}
}

func (r gatedReaderAt) ReadAt(p []byte, off int64) (int, error) {
	close(r.entered)
	<-r.release
	return r.ReaderAt.ReadAt(p, off)
}

func TestUploadCancelWaitsForBodyReadAndRejectsLateReads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		contents := []byte("abcdefgh")
		input := gatedReaderAt{bytes.NewReader(contents), make(chan struct{}), make(chan struct{})}
		impl := new(stubUpload)
		muer := NewMultiUploader(impl, sizedReaderAt{input, int64(len(contents))}, &MultiUploaderConfig{Parallel: 1, BlockSize: 4}, "/target")
		// TmpFile deliberately returns before its body consumer starts a late
		// read, as an HTTP transport can do when an attempt is canceled.
		late := make(chan struct{})
		lateError := make(chan error, 1)
		ctxDone := make(chan struct{})
		impl.tmp = func(ctx context.Context, _ string, _ string, seq int, _ int64, body rio.ReaderLen64) (string, error) {
			if seq != 0 {
				t.Errorf("dispatch of block %d after cancellation", seq)
				return "", ctx.Err()
			}
			go func() {
				var b [1]byte
				_, err := body.Read(b[:]) // still in progress when ctx is canceled
				if err != nil {
					t.Errorf("in-flight read = %v", err)
				}
				<-late
				_, err = body.Read(b[:])
				lateError <- err
			}()
			<-ctx.Done()
			close(ctxDone)
			return "", ctx.Err()
		}
		impl.create = func(string, string, string, int64, map[int]string) error {
			t.Error("merged blocks after cancellation")
			return nil
		}
		canceled := false
		muer.OnCancel(func() { canceled = true })
		finished := make(chan struct{})
		go func() {
			muer.Execute()
			close(finished)
		}()
		<-input.entered
		muer.Cancel()
		<-ctxDone
		select {
		case <-finished:
			t.Error("uploader returned while a body read still owned the file")
		default:
		}
		close(input.release)
		<-finished
		close(late)
		if err := <-lateError; !errors.Is(err, io.ErrClosedPipe) {
			t.Errorf("late body Read = %v, want ErrClosedPipe", err)
		}
		if !canceled || muer.workers[0].splitUnit.buffer != nil || muer.workers[1].splitUnit.buffer != nil {
			t.Fatal("cancellation did not leave both blocks without buffers")
		}
	})
}

func TestUploadCancelUnblocksRateLimit(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		contents := []byte("abcdefgh")
		impl := new(stubUpload)
		muer := NewMultiUploader(impl, sizedReaderAt{bytes.NewReader(contents), int64(len(contents))}, &MultiUploaderConfig{Parallel: 1, BlockSize: 4}, "/target")
		muer.lazyInit()
		muer.rateLimit = speeds.NewRateLimit(1)
		muer.rateLimit.SetInterval(time.Hour)
		defer muer.rateLimit.Stop()
		muer.workers = muer.getWorkerListByInstanceState(&InstanceState{BlockList: SplitBlock(int64(len(contents)), 4)})
		blocked := make(chan struct{})
		impl.tmp = func(ctx context.Context, _, _ string, _ int, _ int64, body rio.ReaderLen64) (string, error) {
			var b [1]byte
			if _, err := body.Read(b[:]); err != nil {
				return "", &MultiError{Terminated: true, Err: err}
			}
			close(blocked)
			_, _ = body.Read(b[:])
			return "", ctx.Err()
		}
		impl.create = func(string, string, string, int64, map[int]string) error {
			t.Error("merged blocks after cancellation")
			return nil
		}
		started := time.Now()
		result := make(chan error, 1)
		go func() { result <- muer.upload() }()
		<-blocked
		synctest.Wait() // the next read is blocked until the limiter is stopped
		muer.Cancel()
		if err := <-result; !errors.Is(err, context.Canceled) {
			t.Errorf("upload = %v, want context.Canceled", err)
		}
		if elapsed := time.Since(started); elapsed != 0 {
			t.Errorf("cancellation waited for the rate limiter: %v", elapsed)
		}
	})
}

func TestUploadGracefulStopPreservesCompletedPart(t *testing.T) {
	const contents = "abcdefgh"
	impl := new(stubUpload)
	muer := NewMultiUploader(impl, sizedReaderAt{bytes.NewReader([]byte(contents)), int64(len(contents))}, &MultiUploaderConfig{Parallel: 1, BlockSize: 4}, "/target")
	impl.tmp = func(ctx context.Context, _, _ string, seq int, _ int64, body rio.ReaderLen64) (string, error) {
		if seq != 0 {
			t.Errorf("dispatch of block %d after graceful stop", seq)
		}
		muer.GracefulStop()
		if data, err := io.ReadAll(body); ctx.Err() != nil || err != nil || string(data) != contents[:4] {
			return "", &MultiError{Terminated: true, Err: fmt.Errorf("active body after graceful stop = %q, %v (ctx %v)", data, err, ctx.Err())}
		}
		return "persisted", nil
	}
	impl.create = func(string, string, string, int64, map[int]string) error {
		t.Error("merged blocks after graceful stop")
		return nil
	}
	muer.OnError(func(err error) { t.Errorf("upload error: %v", err) })
	muer.Execute()
	state := muer.InstanceState()
	if state.BlockList[0].CheckSum != "persisted" || state.BlockList[1].CheckSum != "" || state.BlockList[1].Range.Begin != 4 || state.BlockList[1].Range.End != 8 {
		t.Fatalf("invalid graceful-stop checkpoint: %+v, %+v", state.BlockList[0], state.BlockList[1])
	}
}
