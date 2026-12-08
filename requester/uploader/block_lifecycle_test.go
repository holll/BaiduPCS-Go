package uploader

import (
	"bytes"
	"errors"
	"io"
	"testing"

	"github.com/qjfoidnh/BaiduPCS-Go/requester/transfer"
)

func TestBlockBufferAndSeek(t *testing.T) {
	contents := bytes.Repeat([]byte("abcd123"), BufioReadSize)
	const begin = 11
	end := int64(len(contents) - 10)
	block := newFileBlock(bytes.NewReader(contents), transfer.Range{Begin: begin, End: end}, nil, nil)
	var first [3]byte
	if n, err := block.Read(nil); n != 0 || err != nil || block.buffer != nil {
		t.Fatalf("empty Read = %d, %v, allocated buffer = %t", n, err, block.buffer != nil)
	}
	if n, err := io.ReadFull(block, first[:]); n != len(first) || err != nil || !bytes.Equal(first[:], contents[begin:begin+len(first)]) {
		t.Fatalf("first Read = %q, %d, %v", first, n, err)
	}
	if block.buffer == nil || block.Readed() != 3 || block.Left() != end-begin-3 {
		t.Fatalf("after prefetch: buffer allocated = %t, Readed = %d, Left = %d", block.buffer != nil, block.Readed(), block.Left())
	}
	if pos, err := block.Seek(-1, io.SeekCurrent); pos != 2 || err != nil || block.buffer != nil {
		t.Fatalf("seek from consumed position = %d, %v, retained buffer = %t", pos, err, block.buffer != nil)
	}
	firstRead, err := io.ReadAll(block)
	if err != nil || !bytes.Equal(firstRead, contents[begin+2:end]) || block.buffer != nil {
		t.Fatalf("read from seek: len = %d, err = %v, retained buffer = %t", len(firstRead), err, block.buffer != nil)
	}
	if pos, err := block.Seek(-3, io.SeekEnd); pos != end-begin-3 || err != nil {
		t.Fatalf("seek from end = %d, %v", pos, err)
	}
	if _, err := io.ReadFull(block, first[:]); err != nil || !bytes.Equal(first[:], contents[end-3:end]) || block.buffer != nil {
		t.Fatalf("read final bytes = %q, %v, retained buffer = %t", first, err, block.buffer != nil)
	}
}

func TestClosedAttemptCannotAccessReusedBlock(t *testing.T) {
	data := []byte("0123456789")
	block := newFileBlock(bytes.NewReader(data), transfer.Range{End: int64(len(data))}, nil, nil)
	first := &blockAttempt{fileBlock: block}
	var prefix [2]byte
	if _, err := io.ReadFull(first, prefix[:]); err != nil || block.buffer == nil {
		t.Fatalf("first attempt: err = %v, buffer allocated = %t", err, block.buffer != nil)
	}
	first.close()
	if block.buffer != nil {
		t.Fatal("first attempt retained its partially consumed buffer")
	}
	if _, err := block.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	second := &blockAttempt{fileBlock: block}
	defer second.close()
	if _, err := io.ReadFull(second, prefix[:]); err != nil || string(prefix[:]) != "01" {
		t.Fatalf("retry prefix = %q, %v", prefix, err)
	}
	first.close()
	if _, err := first.Read(prefix[:]); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("old attempt Read = %v, want ErrClosedPipe", err)
	}
	if _, err := first.Seek(0, io.SeekStart); !errors.Is(err, io.ErrClosedPipe) {
		t.Errorf("old attempt Seek = %v, want ErrClosedPipe", err)
	}
	if block.buffer == nil {
		t.Fatal("old attempt took the retry's buffer")
	}
	rest, err := io.ReadAll(second)
	if err != nil || string(rest) != "23456789" {
		t.Fatalf("retry remaining data = %q, %v", rest, err)
	}
}
