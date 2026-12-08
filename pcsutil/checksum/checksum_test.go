package checksum_test

import (
	"bytes"
	"crypto/md5"
	"hash/crc32"
	"os"
	"path/filepath"
	"testing"

	"github.com/qjfoidnh/BaiduPCS-Go/pcsutil/checksum"
)

func TestChecksum(t *testing.T) {
	data := bytes.Repeat([]byte("checksum fixture\n"), checksum.DefaultBufSize/8)
	name := filepath.Join(t.TempDir(), "fixture")
	if err := os.WriteFile(name, data, 0600); err != nil {
		t.Fatal(err)
	}

	wantMD5 := md5.Sum(data)
	wantSliceMD5 := md5.Sum(data[:checksum.DefaultBufSize-3])
	wantCRC32 := crc32.ChecksumIEEE(data)
	for flags := 1; flags <= checksum.CHECKSUM_MD5|checksum.CHECKSUM_SLICE_MD5|checksum.CHECKSUM_CRC32; flags++ {
		lf := checksum.NewLocalFileChecksumWithBufSize(name, checksum.DefaultBufSize, checksum.DefaultBufSize-3)
		if err := lf.OpenPath(); err != nil {
			t.Fatal(err)
		}
		err := lf.Sum(flags)
		lf.Close()
		if err != nil {
			t.Fatal(err)
		}
		var md5, sliceMD5 []byte
		var crc uint32
		if flags&checksum.CHECKSUM_MD5 != 0 {
			md5 = wantMD5[:]
		}
		if flags&checksum.CHECKSUM_SLICE_MD5 != 0 {
			sliceMD5 = wantSliceMD5[:]
		}
		if flags&checksum.CHECKSUM_CRC32 != 0 {
			crc = wantCRC32
		}
		if !bytes.Equal(lf.MD5, md5) || !bytes.Equal(lf.SliceMD5, sliceMD5) || lf.CRC32 != crc {
			t.Errorf("flags %d: got (%x, %x, %08x), want (%x, %x, %08x)", flags, lf.MD5, lf.SliceMD5, lf.CRC32, md5, sliceMD5, crc)
		}
	}
}
