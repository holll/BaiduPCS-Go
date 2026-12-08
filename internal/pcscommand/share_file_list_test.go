package pcscommand

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs"
)

func TestShareListOnlyDoesNotWrite(t *testing.T) {
	const feature = "1abcdefg"
	const link = "https://pan.baidu.com/s/" + feature
	var calls []string
	pcs := newShareTestPCS(func(r *http.Request) (*http.Response, error) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		switch r.Method + " " + r.URL.Path {
		case "GET /s/" + feature:
			return shareTestResponse(shareTestPage), nil
		case "POST /share/verify":
			return shareTestResponse(`{"errno":0}`), nil
		case "GET /share/list":
			q := r.URL.Query()
			if q.Get("shorturl") != "abcdefg" || q.Get("root") != "1" || q.Get("page") != "1" || q.Get("num") != "100" {
				t.Errorf("wrong root query: %s", r.URL)
			}
			return shareTestResponse(`{"errno":0,"list":[]}`), nil
		default:
			return nil, fmt.Errorf("unexpected request, must not transfer or mkdir: %s %s", r.Method, r.URL.Path)
		}
	})
	// Even if write-mode flags are also set, only --list runs.
	runShareTransfer(pcs, link, feature, "abcd", &baidupcs.TransferOption{List: true, Collect: true, Download: true, FsID: "999"})
	want := []string{"GET /s/" + feature, "POST /share/verify", "GET /s/" + feature, "GET /share/list"}
	if !slices.Equal(calls, want) {
		t.Fatalf("requests = %v, want %v", calls, want)
	}
}

func TestShareListNestedPagination(t *testing.T) {
	var calls []string
	l := shareLister{
		maxReqs: 8, maxItems: 10,
		res: shareListResult{ShareID: "123", ShareUK: "456"},
		fetchPage: func(q map[string]string) (baidupcs.ShareListPage, string) {
			if q["num"] != "100" || q["bdstoken"] != "token" {
				t.Errorf("missing query parameters: %v", q)
			}
			dir, n := q["dir"], q["page"]
			calls = append(calls, dir+":"+n)
			if dir != "" && (q["uk"] != "456" || q["shareid"] != "123") {
				t.Errorf("missing subdirectory parameters: %v", q)
			}
			switch dir + ":" + n {
			case ":1":
				return baidupcs.ShareListPage{More: new(true), Items: []baidupcs.ShareListItem{{FsID: 1, Path: "/owner/a", Filename: "a", IsDir: true}}}, ""
			case ":2":
				return baidupcs.ShareListPage{Items: []baidupcs.ShareListItem{{FsID: 2, Path: "/another/b", Filename: "b", Size: 7}}}, ""
			case "/owner/a:1":
				return baidupcs.ShareListPage{Items: []baidupcs.ShareListItem{{FsID: 3, Path: "/owner/a/c", Filename: "c", Size: 11}}}, ""
			default:
				return baidupcs.ShareListPage{}, "unexpected page"
			}
		},
	}
	res, msg := l.collect(map[string]string{"root": "1", "bdstoken": "token"})
	if msg != "" || !res.Complete || res.Requests != 3 || res.FileCount != 2 || res.DirCount != 1 || res.TotalSize != 18 {
		t.Fatalf("result = %+v, err = %q", res, msg)
	}
	if want := []string{":1", ":2", "/owner/a:1"}; !slices.Equal(calls, want) {
		t.Errorf("calls = %v, want %v", calls, want)
	}
	for i, p := range []string{"/a", "/b", "/a/c"} {
		if res.Files[i].Path != p {
			t.Errorf("path %d = %q, want %q", i, res.Files[i].Path, p)
		}
	}
}

func TestShareListStopsWithoutFalseCompleteness(t *testing.T) {
	const dir = "/owner/dir"
	for _, tc := range []struct {
		name                  string
		maxRequests, maxItems int
		sub                   func() (baidupcs.ShareListPage, string)
		truncated             bool
		wantFiles, subErrors  int
	}{
		{"request budget", 1, 4, nil, true, 1, 0},
		{"entry budget", 3, 1, func() (baidupcs.ShareListPage, string) {
			return baidupcs.ShareListPage{Items: []baidupcs.ShareListItem{{FsID: 2, Path: dir + "/file", Filename: "file"}}}, ""
		}, true, 1, 0},
		{"duplicate page", 3, 4, func() (baidupcs.ShareListPage, string) {
			return baidupcs.ShareListPage{Items: []baidupcs.ShareListItem{{FsID: 1, Path: dir + "/duplicate", Filename: "duplicate"}}}, ""
		}, false, 1, 1},
		{"malformed subdirectory", 3, 4, func() (baidupcs.ShareListPage, string) {
			return baidupcs.ShareListPage{}, "invalid response"
		}, false, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := shareLister{
				maxReqs: tc.maxRequests, maxItems: tc.maxItems,
				fetchPage: func(q map[string]string) (baidupcs.ShareListPage, string) {
					if q["dir"] != "" {
						if tc.sub == nil {
							t.Fatal("request budget exceeded")
						}
						return tc.sub()
					}
					return baidupcs.ShareListPage{Items: []baidupcs.ShareListItem{{FsID: 1, Path: dir, Filename: "dir", IsDir: true}}}, ""
				},
			}
			res, msg := l.collect(nilRootParams())
			if msg != "" || res.Complete || res.Truncated != tc.truncated || len(res.Files) != tc.wantFiles || res.SubdirErr != tc.subErrors || res.Requests > tc.maxRequests {
				t.Fatalf("result = %+v, err = %q", res, msg)
			}
		})
	}
}

func nilRootParams() map[string]string { return map[string]string{"root": "1"} }
