package requester

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs/expires"
)

func TestPreferIPv6Candidates(t *testing.T) {
	v4, v6 := net.ParseIP("192.0.2.1"), net.ParseIP("2001:db8::1")
	for _, tt := range []struct {
		name, network string
		ips           []net.IP
		local         net.IP
		prefer        bool
		want, backup  net.IP
	}{
		{name: "default order", network: "tcp", ips: []net.IP{v4, v6}, want: v4},
		{name: "prefer IPv6", network: "tcp", ips: []net.IP{v4, v6}, prefer: true, want: v6, backup: v4},
		{name: "prefer IPv6 v6 first", network: "tcp", ips: []net.IP{v6, v4}, prefer: true, want: v6, backup: v4},
		{name: "IPv4 only", network: "tcp", ips: []net.IP{v4}, prefer: true, want: v4},
		{name: "explicit tcp4", network: "tcp4", ips: []net.IP{v6, v4}, prefer: true, want: v4},
		{name: "explicit tcp6", network: "tcp6", ips: []net.IP{v4, v6}, want: v6},
		{name: "bound to IPv4", network: "tcp", ips: []net.IP{v6, v4}, local: v4, prefer: true, want: v4},
		{name: "bound to IPv6", network: "tcp", ips: []net.IP{v4, v6}, local: v6, prefer: true, want: v6},
		{name: "no usable address", network: "tcp6", ips: []net.IP{v4}, prefer: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			first, backup := tcpCandidates(tt.ips, tt.network, tt.local, tt.prefer)
			if !first.Equal(tt.want) || !backup.Equal(tt.backup) {
				t.Fatalf("addresses = %v, %v; want %v, %v", first, backup, tt.want, tt.backup)
			}
		})
	}
}

func TestPreferIPv6DialFallsBack(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	_, port, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}

	const host = "ipv6-fallback.invalid"
	tcpCache.Store(host, expires.NewDataExpires([]net.IP{net.ParseIP("::1"), net.ParseIP("127.0.0.1")}, time.Minute))
	t.Cleanup(func() { tcpCache.Delete(host) })
	oldPref := preferIPv6.Load()
	t.Cleanup(func() { SetPreferIPv6(oldPref) })

	// The cached IPv6 address has no listener on the selected IPv4 port.
	// Enable the preference after caching so the test also checks it is used at dial time.
	SetPreferIPv6(true)
	conn, err := dialContext(t.Context(), "tcp", net.JoinHostPort(host, port))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if remote := conn.RemoteAddr().(*net.TCPAddr); remote.IP.To4() == nil {
		t.Fatalf("connected to %v, want IPv4 fallback", remote)
	}

	SetPreferIPv6(false)
	if conn, err := dialContext(t.Context(), "tcp", net.JoinHostPort(host, port)); err == nil {
		conn.Close()
		t.Fatal("preference disabled: unexpectedly fell back to IPv4")
	} else if op, ok := errors.AsType[*net.OpError](err); !ok || op.Op != "dial" {
		t.Fatalf("preference disabled: expected a dial error, got %v", err)
	}
}
