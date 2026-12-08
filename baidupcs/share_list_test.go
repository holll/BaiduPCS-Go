package baidupcs

import "testing"

func TestDecodeShareListPage(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		valid      bool
		itemCount  int
	}{
		{"empty", `{"errno":0,"list":[]}`, true, 0},
		{"folder size omitted", `{"errno":0,"list":[{"fs_id":1,"path":"/foo","server_filename":"foo","isdir":1}],"has_more":0}`, true, 1},
		{"file", `{"errno":0,"list":[{"fs_id":9,"path":"/foo/bar","server_filename":"bar","isdir":0,"size":0,"md5":"ab"}]}`, true, 1},
		{"invalid JSON", "<html>", false, 0},
		{"missing errno", `{"list":[]}`, false, 0},
		{"null errno", `{"errno":null,"list":[]}`, false, 0},
		{"missing list", `{"errno":0}`, false, 0},
		{"null list", `{"errno":0,"list":null}`, false, 0},
		{"non-array list", `{"errno":0,"list":{}}`, false, 0},
		{"server error", `{"errno":8001,"list":[]}`, false, 0},
		{"null item", `{"errno":0,"list":[null]}`, false, 0},
		{"file without size", `{"errno":0,"list":[{"fs_id":1,"path":"/foo","server_filename":"foo","isdir":0}]}`, false, 0},
		{"dot-dot path", `{"errno":0,"list":[{"fs_id":1,"path":"/foo/../bar","server_filename":"bar","isdir":1}]}`, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, msg := decodeShareListPage([]byte(tc.body))
			if (msg == "") != tc.valid || len(got.Items) != tc.itemCount {
				t.Fatalf("decode got %+v, %q", got, msg)
			}
		})
	}
}
