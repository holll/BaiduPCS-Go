package requester

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	mathrand "math/rand"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs/expires"
	"github.com/qjfoidnh/BaiduPCS-Go/baidupcs/expires/cachemap"
	"github.com/rs/dnscache"
)

const (
	// MaxDuration 最大的Duration
	MaxDuration = 1<<63 - 1
)

var (
	localTCPAddrList atomic.Pointer[[]*net.TCPAddr]
	preferIPv6       atomic.Bool

	// ProxyAddr 代理地址
	ProxyAddr string

	// 指定走ProxyAddr的域名
	ProxyHostnameRules string

	// ErrProxyAddrEmpty 代理地址为空
	ErrProxyAddrEmpty = errors.New("proxy addr is empty")

	tcpCache = cachemap.GlobalCacheOpMap.LazyInitCachePoolOp("requester/tcp")

	// dnsResolver 通过 singleflight 合并同 host 查询；dnsLookupMu 串行化对标准库解析器的调用，
	// 避免并发 Lookup 时在 tryOneName 路径触发 panic。
	dnsResolver = &dnscache.Resolver{
		Timeout: 30 * time.Second,
	}
	dnsLookupMu sync.Mutex
)

// SetLocalTCPAddrList 设置网卡地址
func SetLocalTCPAddrList(ips ...string) {
	list := make([]*net.TCPAddr, 0, len(ips))
	for k := range ips {
		p := net.ParseIP(ips[k])
		if p == nil {
			continue
		}

		list = append(list, &net.TCPAddr{
			IP: p,
		})
	}
	localTCPAddrList.Store(&list)
}

// SetPreferIPv6 设置新 TCP 连接是否优先尝试 IPv6；不可用时回退到 IPv4。
func SetPreferIPv6(b bool) {
	preferIPv6.Store(b)
}

func proxyFunc(req *http.Request) (*url.URL, error) {
	u, err := checkProxyAddr(ProxyAddr)
	if err != nil {
		return http.ProxyFromEnvironment(req)
	}

	if ProxyHostnameRules != "" {
		if strings.Contains(ProxyHostnameRules, req.URL.Hostname()) {
			return u, err
		} else {
			return http.ProxyFromEnvironment(req)
		}
	}
	return u, err
}

func getLocalTCPAddr() *net.TCPAddr {
	addrs := localTCPAddrList.Load()
	if addrs == nil || len(*addrs) == 0 {
		return nil
	}
	return (*addrs)[mathrand.Intn(len(*addrs))]
}

func getDialer() *net.Dialer {
	d := &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	if addr := getLocalTCPAddr(); addr != nil {
		d.LocalAddr = addr
	}
	return d
}

func checkProxyAddr(proxyAddr string) (u *url.URL, err error) {
	if proxyAddr == "" {
		return nil, ErrProxyAddrEmpty
	}

	host, port, err := net.SplitHostPort(proxyAddr)
	if err == nil {
		u = &url.URL{
			Host: net.JoinHostPort(host, port),
		}
		return
	}

	u, err = url.Parse(proxyAddr)
	if err == nil {
		return
	}

	return
}

// SetGlobalProxy 设置代理
func SetGlobalProxy(proxyAddr string) {
	ProxyAddr = proxyAddr
}

// SetProxyHostnameRules 设置走代理的域名列表
func SetProxyHostnameRules(hostnames string) {
	ProxyHostnameRules = hostnames
}

// SetTCPHostBind 设置host绑定ip
func SetTCPHostBind(host, ip string) {
	if parsed := net.ParseIP(ip); parsed != nil {
		tcpCache.Store(host, expires.NewDataExpires([]net.IP{parsed}, MaxDuration))
	}
}

func getServerName(address string) string {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return address
	}
	return host
}

func resolveTCPHost(ctx context.Context, host string) (ips []net.IP, err error) {
	if parsed := net.ParseIP(host); parsed != nil {
		return []net.IP{parsed}, nil
	}

	// 标准库 DNS 偶发 panic 时转为 error，避免进程崩溃。
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("dns lookup panic for %q: %v", host, r)
		}
	}()

	addrs, err := lookupTCPHost(ctx, host)
	if err != nil {
		return nil, err
	}
	ips = make([]net.IP, 0, len(addrs))
	for _, addr := range addrs {
		if ip := net.ParseIP(addr); ip != nil {
			ips = append(ips, ip)
		}
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no IP addresses found for host %q", host)
	}
	return ips, nil
}

func lookupTCPHost(ctx context.Context, host string) ([]string, error) {
	dnsLookupMu.Lock()
	defer dnsLookupMu.Unlock()
	return dnsResolver.LookupHost(ctx, host)
}

// tcpCandidates returns the primary address and, for dual-stack dialing in
// IPv6-preferred mode, an IPv4 fallback. An explicit family always wins.
func tcpCandidates(ips []net.IP, network string, local net.IP, preferV6 bool) (primary, fallback net.IP) {
	var firstV4 net.IP
	for _, ip := range ips {
		v4 := ip.To4() != nil
		if (network == "tcp4" && !v4) || (network == "tcp6" && v4) ||
			(len(local) != 0 && !local.IsUnspecified() && (local.To4() != nil) != v4) {
			continue
		}
		if !preferV6 || network != "tcp" {
			return ip, nil
		}
		if v4 {
			if firstV4 == nil {
				firstV4 = ip
			}
		} else if primary == nil {
			primary = ip
		}
	}
	if primary == nil {
		return firstV4, nil
	}
	return primary, firstV4
}

func dialContext(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := getDialer()
	if network != "tcp" && network != "tcp4" && network != "tcp6" {
		return dialer.DialContext(ctx, network, address)
	}
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	data, err := cachemap.GlobalCacheOpMap.CacheOperationWithError("requester/tcp", host, func() (expires.DataExpires, error) {
		ips, err := resolveTCPHost(ctx, host)
		if err != nil {
			return nil, err
		}
		return expires.NewDataExpires(ips, 10*time.Minute), nil
	})
	if err != nil {
		return nil, err
	}
	var localIP net.IP
	if local, ok := dialer.LocalAddr.(*net.TCPAddr); ok {
		localIP = local.IP
	}
	first, fallback := tcpCandidates(data.Data().([]net.IP), network, localIP, preferIPv6.Load())
	if first == nil {
		return nil, fmt.Errorf("no usable %s address for host %q", network, host)
	}
	if fallback == nil {
		return dialer.DialContext(ctx, network, net.JoinHostPort(first.String(), port))
	}

	// Give IPv6 a head start without making an unreachable IPv6 route block IPv4.
	firstCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	conn, err := dialer.DialContext(firstCtx, network, net.JoinHostPort(first.String(), port))
	cancel()
	if err == nil || ctx.Err() != nil {
		return conn, err
	}
	conn, fallbackErr := dialer.DialContext(ctx, network, net.JoinHostPort(fallback.String(), port))
	if fallbackErr != nil {
		return nil, errors.Join(err, fallbackErr)
	}
	return conn, nil
}

func (h *HTTPClient) dialTLSFunc() func(network, address string) (tlsConn net.Conn, err error) {
	return func(network, address string) (tlsConn net.Conn, err error) {
		conn, err := dialContext(context.Background(), network, address)
		if err != nil {
			return nil, err
		}

		return tls.Client(conn, &tls.Config{
			ServerName:         getServerName(address),
			InsecureSkipVerify: !h.https,
		}), nil
	}
}
