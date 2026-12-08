package getip

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/qjfoidnh/BaiduPCS-Go/requester"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestGetIP(t *testing.T) {
	const want = "192.0.2.1"
	for _, tc := range []struct {
		name, url, response string
		fetch               func(*requester.HTTPClient) (string, error)
	}{
		{"ipify", "https://api.ipify.org", want, IPInfoByClient},
		{"netease", "http://mam.netease.com/api/config/getClientIp", `{"result":"192.0.2.1","code":200}`, IPInfoFromNeteaseByClient},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := requester.NewHTTPClient()
			client.SetKeepAlive(false) // Initialize the wrapper before replacing its transport.
			client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != tc.url || r.Method != http.MethodGet {
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
				}
				return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(tc.response))}, nil
			})
			if got, err := tc.fetch(client); err != nil || got != want {
				t.Errorf("got (%q, %v), want (%q, nil)", got, err, want)
			}
		})
	}
}
