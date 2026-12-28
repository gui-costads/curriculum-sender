package http

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestParseProxies(t *testing.T) {
	if got, err := ParseProxies([]string{"127.0.0.1", "::1", "10.1.2.3/8"}); err != nil || len(got) != 3 || got[2].String() != "10.0.0.0/8" {
		t.Errorf("got %v, %v", got, err)
	}
	if got, err := ParseProxies(nil); err != nil || len(got) != 0 {
		t.Errorf("empty: %v, %v", got, err)
	}
	// Trusting everyone would let any visitor choose their own address.
	for _, bad := range []string{"caddy", "10.0.0.0/99", "0.0.0.0/0", "::/0"} {
		if got, err := ParseProxies([]string{bad}); err == nil {
			t.Errorf("ParseProxies(%q) = %v, want an error", bad, got)
		}
	}
}

func TestBehindProxy(t *testing.T) {
	proxies, err := ParseProxies([]string{"127.0.0.1", "10.0.0.0/8"})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, remote string
		forwarded    []string
		want         string
	}{
		{"the address the proxy saw", "127.0.0.1:5000", []string{"203.0.113.7"}, "203.0.113.7"},
		{"what the visitor wrote before it is ignored", "127.0.0.1:5000", []string{"198.51.100.1, 203.0.113.7"}, "203.0.113.7"},
		{"also in a header of its own", "127.0.0.1:5000", []string{"198.51.100.1", "203.0.113.7"}, "203.0.113.7"},
		{"two proxies", "127.0.0.1:5000", []string{"198.51.100.1, 203.0.113.7, 10.0.0.2"}, "203.0.113.7"},
		{"the proxy as an IPv4 inside IPv6", "[::ffff:127.0.0.1]:5000", []string{"203.0.113.7"}, "203.0.113.7"},
		{"an IPv6 visitor counts as its /64", "127.0.0.1:5000", []string{"2001:db8:1:2::9"}, "2001:db8:1:2::/64"},
		{"not from the proxy: the header is a lie", "203.0.113.99:5000", []string{"198.51.100.1"}, "203.0.113.99"},
		{"no header", "127.0.0.1:5000", nil, "127.0.0.1"},
		{"garbage does not reveal what is before it", "127.0.0.1:5000", []string{"198.51.100.1, garbage"}, "127.0.0.1"},
		{"only proxies", "127.0.0.1:5000", []string{"10.0.0.2"}, "127.0.0.1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/", nil)
			r.RemoteAddr = tt.remote
			for _, v := range tt.forwarded {
				r.Header.Add("X-Forwarded-For", v)
			}
			var got string
			behindProxy(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = clientAddress(r) }), proxies).
				ServeHTTP(httptest.NewRecorder(), r)
			if got != tt.want {
				t.Errorf("address = %q, want %q", got, tt.want)
			}
		})
	}
}

// Through the whole router: without a configured proxy the header is nothing.
func TestRouter_ForwardedForNeedsTheSetting(t *testing.T) {
	for _, tt := range []struct {
		proxies []string
		want    string
	}{{nil, "192.0.2.1"}, {[]string{"192.0.2.1"}, "203.0.113.7"}} {
		f := &fakeProfileManager{}
		s := testServices()
		s.Profiles = f
		cfg := testConfig
		var err error
		if cfg.TrustedProxies, err = ParseProxies(tt.proxies); err != nil {
			t.Fatal(err)
		}
		send(NewRouter(s, cfg), "GET", "/api/account", "", map[string]string{"Cookie": "__Host-session=T", "X-Forwarded-For": "203.0.113.7"})
		if f.me.Address != tt.want {
			t.Errorf("proxies %v: address %q, want %q", tt.proxies, f.me.Address, tt.want)
		}
	}
}
