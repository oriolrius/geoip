package clientip_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oriolrius/geoip/internal/clientip"
)

func TestClientIP(t *testing.T) {
	r, err := clientip.New([]string{"172.22.0.0/16", "10.0.0.1", ""})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name, remote, xff, xreal, want string
	}{
		{"direct client, headers ignored", "203.0.113.9:5000", "1.2.3.4", "1.2.3.4", "203.0.113.9"},
		{"trusted proxy, xff", "172.22.0.27:4000", "198.51.100.7", "", "198.51.100.7"},
		{"forged left part ignored", "172.22.0.27:4000", "6.6.6.6, 198.51.100.7", "", "198.51.100.7"},
		{"chain of trusted proxies", "10.0.0.1:1", "198.51.100.7, 172.22.0.5", "", "198.51.100.7"},
		{"single untrusted hop", "172.22.0.27:4000", "6.6.6.6", "", "6.6.6.6"},
		{"x-real-ip when no xff", "172.22.0.27:4000", "", "198.51.100.8", "198.51.100.8"},
		{"trusted proxy, no header", "172.22.0.27:4000", "", "", "172.22.0.27"},
		{"broken hop stops the walk", "172.22.0.27:4000", "198.51.100.7, junk", "", "172.22.0.27"},
		{"ipv6 peer", "[2001:db8::1]:443", "", "", "2001:db8::1"},
		{"ipv4-mapped peer", "[::ffff:203.0.113.9]:443", "", "", "203.0.113.9"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/me", nil)
			req.RemoteAddr = c.remote
			if c.xff != "" {
				req.Header.Set("X-Forwarded-For", c.xff)
			}
			if c.xreal != "" {
				req.Header.Set("X-Real-IP", c.xreal)
			}
			got, err := r.ClientIP(req)
			if err != nil {
				t.Fatal(err)
			}
			if got.String() != c.want {
				t.Fatalf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestBadTrustedProxy(t *testing.T) {
	for _, s := range []string{"nope", "10.0.0.0/99"} {
		if _, err := clientip.New([]string{s}); err == nil {
			t.Fatalf("%q accepted", s)
		}
	}
}

func TestBadRemoteAddr(t *testing.T) {
	r, _ := clientip.New(nil)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "garbage"
	if _, err := r.ClientIP(req); err == nil {
		t.Fatal("no error")
	}
}
