package fetcher

import (
	"errors"
	"testing"
)

// checkAddr gets the address the dialer is about to connect to — already
// resolved by DNS — so a public-looking domain that points to an internal
// IP is caught too.
func TestCheckAddr(t *testing.T) {
	tests := []struct {
		addr    string
		allowed bool
	}{
		{"93.184.215.14:443", true},
		{"93.184.215.14:80", true},
		{"[2606:2800:21f:cb07:6820:80da:af6b:8b2c]:443", true},

		{"93.184.215.14:22", false},       // only web ports
		{"93.184.215.14:5432", false},     // e.g. a database
		{"127.0.0.1:443", false},          // loopback: this machine
		{"[::1]:443", false},              //
		{"10.0.0.5:443", false},           // private networks
		{"172.16.3.4:443", false},         //
		{"192.168.0.1:80", false},         // the home router
		{"[fd00::1]:443", false},          // IPv6 private (ULA)
		{"169.254.169.254:80", false},     // link-local: cloud metadata (credentials)
		{"[fe80::1]:443", false},          //
		{"0.0.0.0:80", false},             // "this host"
		{"100.64.0.1:443", false},         // carrier-grade NAT / Tailscale
		{"[::ffff:127.0.0.1]:443", false}, // IPv4 hidden inside IPv6
		{"[64:ff9b::7f00:1]:443", false},  // NAT64 of 127.0.0.1
		{"[2002:7f00:1::]:443", false},    // 6to4 of 127.0.0.1
		{"224.0.0.1:443", false},          // multicast
		{"255.255.255.255:443", false},    // broadcast
		{"not-an-address", false},
	}
	for _, tt := range tests {
		err := checkAddr(tt.addr)
		if tt.allowed && err != nil {
			t.Errorf("%s: refused (%v), want allowed", tt.addr, err)
		}
		if !tt.allowed && !errors.Is(err, errForbiddenAddress) {
			t.Errorf("%s: err = %v, want errForbiddenAddress", tt.addr, err)
		}
	}
}
