package uploader_test

import (
	"bytes"
	"fmt"
	"runtime"
	"testing"

	"github.com/qjfoidnh/BaiduPCS-Go/requester/transfer"
	"github.com/qjfoidnh/BaiduPCS-Go/requester/uploader"
)

func BenchmarkUploadBlockQueue(b *testing.B) {
	reader := bytes.NewReader(nil)
	for _, blocks := range []int{256, 2048} {
		b.Run(fmt.Sprintf("blocks=%d", blocks), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				units := make([]uploader.SplitUnit, blocks)
				for i := range units {
					begin := int64(i) << 26
					units[i] = uploader.NewBufioSplitUnit(reader, transfer.Range{Begin: begin, End: begin + (1 << 26)}, nil, nil)
				}
				runtime.KeepAlive(units)
			}
		})
	}
}

func BenchmarkUploadBlockRead(b *testing.B) {
	const blockSize = 1 << 20
	reader := bytes.NewReader(make([]byte, blockSize))
	buf := make([]byte, 32<<10)
	b.ReportAllocs()
	b.SetBytes(blockSize)
	for b.Loop() {
		unit := uploader.NewBufioSplitUnit(reader, transfer.Range{End: blockSize}, nil, nil)
		for left := blockSize; left > 0; {
			n, err := unit.Read(buf)
			if err != nil || n == 0 {
				b.Fatalf("Read = %d, %v with %d bytes left", n, err, left)
			}
			left -= n
		}
	}
}
