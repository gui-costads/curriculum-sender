package main

import (
	"net/http"
	"testing"
	"time"
)

// The API speaks plain HTTP: listening only on this machine is what keeps
// passwords off the network. ":"+port once made it listen on every network interface while
// HTTP_HOST only changed the log line; these tests keep that from coming back.
func TestNewServer_ListensOnHTTPHost(t *testing.T) {
	tests := []struct {
		name, host, port, want string
	}{
		{"default: this machine only", "", "", "127.0.0.1:8080"},
		{"IPv6 loopback", "::1", "9000", "[::1]:9000"},
		{"exposing is a choice", "0.0.0.0", "8080", "0.0.0.0:8080"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HTTP_HOST", tt.host)
			t.Setenv("HTTP_PORT", tt.port)

			srv := newServer(listenAddr(), http.NotFoundHandler())

			if srv.Addr != tt.want {
				t.Errorf("Addr = %q, want %q", srv.Addr, tt.want)
			}
		})
	}
}

// Without these, a slow client could hold connections open forever.
func TestNewServer_Timeouts(t *testing.T) {
	srv := newServer("127.0.0.1:8080", http.NotFoundHandler())

	if srv.ReadHeaderTimeout != 5*time.Second || srv.ReadTimeout != time.Minute || srv.IdleTimeout != 2*time.Minute {
		t.Errorf("timeouts = %v / %v / %v", srv.ReadHeaderTimeout, srv.ReadTimeout, srv.IdleTimeout)
	}
	if srv.WriteTimeout != 0 {
		t.Errorf("WriteTimeout = %v, want none: POST /api/jobs waits for Claude", srv.WriteTimeout)
	}
}

// A wrong value must stop the start: silently ignored, every visitor would
// count as one.
func TestConfig_TrustedProxy(t *testing.T) {
	t.Setenv("HTTP_ALLOWED_HOSTS", "CV.example.com")
	t.Setenv("TRUSTED_PROXY", "127.0.0.1, ::1")
	cfg, err := httpConfig()
	if err != nil || len(cfg.TrustedProxies) != 2 || cfg.AllowedHosts[len(cfg.AllowedHosts)-1] != "cv.example.com" {
		t.Errorf("config = %+v, %v", cfg, err)
	}
	t.Setenv("TRUSTED_PROXY", "caddy")
	if _, err := httpConfig(); err == nil {
		t.Error("an invalid TRUSTED_PROXY was accepted")
	}
}
