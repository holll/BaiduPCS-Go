package pcsutil_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/qjfoidnh/BaiduPCS-Go/pcsutil"
)

func TestWalkDir(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	wantFile := filepath.Join(sub, "match.TXT")
	for name, data := range map[string]string{wantFile: "data", filepath.Join(dir, "empty.txt"): "", filepath.Join(dir, "other.log"): "data"} {
		if err := os.WriteFile(name, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := pcsutil.WalkDir(dir, ".txt")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{wantFile}; !slices.Equal(got, want) {
		t.Errorf("WalkDir = %q, want %q", got, want)
	}
}
