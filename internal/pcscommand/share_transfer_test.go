package pcscommand

import (
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs"
	"github.com/qjfoidnh/BaiduPCS-Go/requester"
)

func TestParseShareLink(t *testing.T) {
	for _, tc := range []struct {
		name, input, feature, code string
		args                       []string
	}{
		{name: "public legacy code", input: "https://pan.baidu.com/s/1abcdefg", feature: "1abcdefg"},
		{name: "public long code", input: "https://pan.baidu.com/s/1Ur_pF4kgOO1289gfSOK7NQ", feature: "1Ur_pF4kgOO1289gfSOK7NQ"},
		{name: "no scheme", input: "pan.baidu.com/s/1abcdefg", feature: "1abcdefg"},
		{name: "explicit code", input: "https://pan.baidu.com/s/1abcdefg", args: []string{"abcd"}, feature: "1abcdefg", code: "abcd"},
		{name: "explicit empty for public", input: "https://pan.baidu.com/s/1abcdefg", args: []string{""}, feature: "1abcdefg"},
		{name: "pasted text", input: "分享文件：链接：https://pan.baidu.com/s/1abcdefg?other=x&pwd=684a 提取码：684a", feature: "1abcdefg", code: "684a"},
		{name: "init link", input: "https://pan.baidu.com/share/init?surl=abcdefg&pwd=abcd", feature: "1abcdefg", code: "abcd"},
		{name: "missing short code", input: "https://pan.baidu.com/share/init"},
		{name: "empty code parameter", input: "https://pan.baidu.com/s/1abcdefg?pwd="},
		{name: "short code parameter", input: "https://pan.baidu.com/s/1abcdefg?pwd=abc"},
		{name: "long code parameter", input: "https://pan.baidu.com/s/1abcdefg?pwd=abcdef"},
		{name: "duplicated code parameter", input: "https://pan.baidu.com/s/1abcdefg?pwd=abcd&pwd=abcd"},
		{name: "invalid query escaping", input: "https://pan.baidu.com/s/1abcdefg?pwd=%zz"},
		{name: "invalid explicit code", input: "https://pan.baidu.com/s/1abcdefg", args: []string{"a"}},
		{name: "foreign domain", input: "https://example.invalid/s/1abcdefg", args: []string{"abcd"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, feature, code, errMsg := parseShareLink(append([]string{tc.input}, tc.args...))
			if feature != tc.feature || code != tc.code || (tc.feature == "") != (errMsg != "") {
				t.Fatalf("got (%q, %q, %q), want feature %q and code %q", feature, code, errMsg, tc.feature, tc.code)
			}
		})
	}
}

type shareRoundTripper func(*http.Request) (*http.Response, error)

func (f shareRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func newShareTestPCS(transport shareRoundTripper) *baidupcs.BaiduPCS {
	client := requester.NewHTTPClient()
	client.SetKeepAlive(true)
	client.Transport = transport
	return baidupcs.NewPCSWithClient(1, client)
}

func shareTestResponse(body string) *http.Response {
	return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}

const shareTestPage = `{"loginstate":1,"shareid":123,"share_uk":456,"bdstoken":"fixture"}`

func TestAccessShareVerification(t *testing.T) {
	const feature = "1abcdefg"
	const link = "https://pan.baidu.com/s/" + feature
	for _, tc := range []struct {
		name, code, verifyBody, wantErr string
		wantPaths                       []string
	}{
		{"public", "", "", "", []string{"/s/" + feature, "/s/" + feature}},
		{"protected", "abcd", `{"errno":0}`, "", []string{"/s/" + feature, "/share/verify", "/s/" + feature}},
		{"wrong code", "abcd", `{"errno":-9}`, "提取码错误", []string{"/s/" + feature, "/share/verify"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var paths []string
			pcs := newShareTestPCS(func(r *http.Request) (*http.Response, error) {
				paths = append(paths, r.URL.Path)
				switch r.URL.Path {
				case "/s/" + feature:
					return shareTestResponse(shareTestPage), nil
				case "/share/verify":
					if r.Method != http.MethodPost || r.FormValue("pwd") != tc.code {
						t.Errorf("unexpected verify request: %s pwd=%q", r.Method, r.FormValue("pwd"))
					}
					ms, err := strconv.ParseInt(r.URL.Query().Get("time"), 10, 64)
					if err != nil || ms <= 1<<31 {
						t.Errorf("verify timestamp was truncated: %s", r.URL.RawQuery)
					}
					return shareTestResponse(tc.verifyBody), nil
				default:
					return nil, fmt.Errorf("unexpected request: %s", r.URL)
				}
			})
			tokens, errMsg := accessShare(pcs, link, feature, tc.code)
			if errMsg != tc.wantErr || !slices.Equal(paths, tc.wantPaths) || (tc.wantErr == "" && tokens["shareid"] != "123") {
				t.Fatalf("tokens=%v, err=%q, paths=%v; want err=%q, paths=%v", tokens, errMsg, paths, tc.wantErr, tc.wantPaths)
			}
		})
	}
}
