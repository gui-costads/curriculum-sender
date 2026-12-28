package http

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
)

// ParseProxies reads the addresses (or ranges, "10.0.0.0/8") of the proxies
// in front of the API.
func ParseProxies(list []string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, item := range list {
		p, err := netip.ParsePrefix(item)
		if err != nil {
			addr, addrErr := netip.ParseAddr(item)
			if addrErr != nil {
				return nil, fmt.Errorf("%q is not an IP address or range", item)
			}
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		if p.Bits() == 0 {
			return nil, fmt.Errorf("%q would trust everyone", item)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// behindProxy makes RemoteAddr the visitor's address when the connection
// comes from one of proxies; the waits after mistakes and the security log
// depend on it. Any visitor can write X-Forwarded-For, but each proxy adds
// at the end the address it saw. So it is read from the end, skipping our
// own proxies: the first other address is the last one we can believe.
func behindProxy(next http.Handler, proxies []netip.Prefix) http.Handler {
	trusted := func(a netip.Addr) bool {
		return slices.ContainsFunc(proxies, func(p netip.Prefix) bool { return p.Contains(a) })
	}
	var warn sync.Once
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		forwarded := r.Header.Values("X-Forwarded-For")
		if len(proxies) == 0 && len(forwarded) > 0 {
			warn.Do(func() {
				slog.Warn("a request came through a proxy, but TRUSTED_PROXY is empty: every visitor counts as one address, so one person's sign-in mistakes make everybody wait")
			})
		}
		peer, err := netip.ParseAddrPort(r.RemoteAddr)
		if err != nil || !trusted(peer.Addr().Unmap()) {
			next.ServeHTTP(w, r)
			return
		}
		hops := strings.Split(strings.Join(forwarded, ","), ",")
		for _, hop := range slices.Backward(hops) {
			addr, err := netip.ParseAddr(strings.TrimSpace(hop))
			if err != nil {
				break // nothing before it can be believed: the proxy's address stays
			}
			if addr = addr.Unmap(); !trusted(addr) {
				r = r.Clone(r.Context()) // a handler must not change the request it got
				r.RemoteAddr = net.JoinHostPort(addr.String(), "0")
				break
			}
		}
		next.ServeHTTP(w, r)
	})
}
