package fetcher

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// SSRF (server-side request forgery): the job link comes from outside, and
// the server is the one that opens it. Without a guard, a link like
// http://192.168.0.1/ or http://169.254.169.254/ (cloud credentials) makes
// the API reach places only it can reach. Job pages are public web pages,
// so anything else is refused.

var errForbiddenAddress = errors.New("the link points to an internal or non-web address")

// Prefixes that IsGlobalUnicast/IsPrivate do not cover but that still lead
// inside: shared/benchmark/reserved IPv4 ranges, and IPv6 forms that carry
// an IPv4 address (NAT64, 6to4), which could carry 127.0.0.1.
var forbiddenPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"),
	netip.MustParsePrefix("64:ff9b:1::/48"),
	netip.MustParsePrefix("2002::/16"),
}

// checkAddr decides whether the dialer may connect to address ("ip:port").
func checkAddr(address string) error {
	ap, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("%w: %q", errForbiddenAddress, address)
	}
	if p := ap.Port(); p != 80 && p != 443 {
		return fmt.Errorf("%w: port %d", errForbiddenAddress, p)
	}
	ip := ap.Addr().Unmap() // ::ffff:127.0.0.1 is just 127.0.0.1
	if !ip.IsGlobalUnicast() || ip.IsPrivate() {
		// IsGlobalUnicast is false for loopback, link-local, multicast,
		// unspecified and broadcast; IsPrivate covers 10/8, 172.16/12,
		// 192.168/16 and fc00::/7.
		return fmt.Errorf("%w: %s", errForbiddenAddress, ip)
	}
	for _, p := range forbiddenPrefixes {
		if p.Contains(ip) {
			return fmt.Errorf("%w: %s", errForbiddenAddress, ip)
		}
	}
	return nil
}

// guardedClient is an HTTP client that can only reach public web addresses.
//
// The check runs in Dialer.Control, i.e. on the IP the connection is really
// opened to, after DNS resolution. Checking the URL's text would not be
// enough: a public domain can resolve to 127.0.0.1 (or change its answer
// between our check and the connection — DNS rebinding). It also runs again
// for every redirect, since each one dials a new connection.
func guardedClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{
		Timeout: timeout,
		Control: func(_, address string, _ syscall.RawConn) error { return checkAddr(address) },
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = dialer.DialContext
	// A proxy from the environment would make us dial the proxy, not the
	// job's site, and the guard would check the wrong address.
	transport.Proxy = nil
	return &http.Client{Timeout: timeout, Transport: transport}
}
