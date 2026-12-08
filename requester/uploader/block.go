package uploader

import (
	"bufio"
	"fmt"
	"io"
	"sync"
	"sync/atomic"

	"github.com/qjfoidnh/BaiduPCS-Go/requester/rio/speeds"
	"github.com/qjfoidnh/BaiduPCS-Go/requester/transfer"
)

type (
	// SplitUnit 将 io.ReaderAt 分割单元
	SplitUnit interface {
		Readed64
		io.Seeker
		Range() transfer.Range
		Left() int64
	}

	fileBlock struct {
		readRange     transfer.Range
		readerAt      io.ReaderAt
		speedsStatRef *speeds.Speeds
		rateLimit     *speeds.RateLimit
		readed        atomic.Int64

		mu      sync.Mutex
		section io.SectionReader
		buffer  *bufio.Reader
	}

	// blockAttempt is a revocable view of a block. A transport can retain its
	// request body after TmpFile returns, so every attempt needs its own view.
	blockAttempt struct {
		*fileBlock
		closed bool // protected by fileBlock.mu
	}
)

var blockReaders = sync.Pool{
	New: func() any { return bufio.NewReaderSize(nil, BufioReadSize) },
}

// SplitBlock 文件分块
func SplitBlock(fileSize, blockSize int64) (blockList []*BlockState) {
	gen := transfer.NewRangeListGenBlockSize(fileSize, 0, blockSize)
	rangeCount := gen.RangeCount()
	blockList = make([]*BlockState, 0, rangeCount)
	for range rangeCount {
		id, r := gen.GenRange()
		blockList = append(blockList, &BlockState{
			ID:    id,
			Range: *r,
		})
	}
	return
}

// NewBufioSplitUnit io.ReaderAt 实现 SplitUnit 接口，首次读取时才分配缓冲。
func NewBufioSplitUnit(readerAt io.ReaderAt, readRange transfer.Range, speedsStat *speeds.Speeds, rateLimit *speeds.RateLimit) SplitUnit {
	return newFileBlock(readerAt, readRange, speedsStat, rateLimit)
}

func newFileBlock(readerAt io.ReaderAt, readRange transfer.Range, speedsStat *speeds.Speeds, rateLimit *speeds.RateLimit) *fileBlock {
	return &fileBlock{
		readerAt:      readerAt,
		readRange:     readRange,
		speedsStatRef: speedsStat,
		rateLimit:     rateLimit,
	}
}

func (fb *fileBlock) Read(b []byte) (int, error) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return fb.read(b)
}

// read requires fb.mu. Track the bytes delivered to the caller, not the
// section reader's position, which includes unread prefetched bytes.
func (fb *fileBlock) read(b []byte) (int, error) {
	pos := fb.readed.Load()
	if pos >= fb.Len() {
		return 0, io.EOF
	}
	if len(b) == 0 {
		return 0, nil
	}
	if fb.buffer == nil {
		fb.section = *io.NewSectionReader(fb.readerAt, fb.readRange.Begin+pos, fb.Len()-pos)
		fb.buffer = blockReaders.Get().(*bufio.Reader)
		fb.buffer.Reset(&fb.section)
	}
	n, err := fb.buffer.Read(b)
	if err != nil || pos+int64(n) == fb.Len() {
		fb.releaseBuffer()
	}
	if n > 0 {
		if fb.rateLimit != nil {
			fb.rateLimit.Add(int64(n))
		}
		fb.readed.Store(pos + int64(n))
		if fb.speedsStatRef != nil {
			fb.speedsStatRef.Add(int64(n))
		}
	}
	return n, err
}

// releaseBuffer requires fb.mu. Reset detaches the reader and any unread data
// before sharing the buffer with another block or upload.
func (fb *fileBlock) releaseBuffer() {
	if fb.buffer != nil {
		fb.buffer.Reset(nil)
		blockReaders.Put(fb.buffer)
		fb.buffer = nil
	}
}

func (fb *fileBlock) Seek(offset int64, whence int) (int64, error) {
	fb.mu.Lock()
	defer fb.mu.Unlock()
	return fb.seek(offset, whence)
}

// seek requires fb.mu.
func (fb *fileBlock) seek(offset int64, whence int) (int64, error) {
	pos := fb.readed.Load()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += pos
	case io.SeekEnd:
		offset += fb.Len()
	default:
		return 0, fmt.Errorf("unsupport whence: %d", whence)
	}
	offset = max(0, offset)
	if offset != pos {
		fb.releaseBuffer()
		fb.readed.Store(offset)
	}
	return offset, nil
}

func (a *blockAttempt) Read(b []byte) (int, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return 0, io.ErrClosedPipe
	}
	return a.read(b)
}

func (a *blockAttempt) Seek(offset int64, whence int) (int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return 0, io.ErrClosedPipe
	}
	return a.seek(offset, whence)
}

func (a *blockAttempt) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.closed {
		a.closed = true
		a.releaseBuffer()
	}
}

func (fb *fileBlock) Len() int64 {
	return fb.readRange.End - fb.readRange.Begin
}

func (fb *fileBlock) Left() int64 {
	return fb.Len() - fb.Readed()
}

func (fb *fileBlock) Range() transfer.Range {
	return fb.readRange
}

func (fb *fileBlock) Readed() int64 {
	return fb.readed.Load()
}
