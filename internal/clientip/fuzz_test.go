package clientip_test

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/oriolrius/geoip/internal/clientip"
)

// FuzzClientIP: forged forwarding headers must never crash the resolver, and an
// untrusted peer must always be answered with its own address.
func FuzzClientIP(f *testing.F) {
	f.Add("203.0.113.9:1", "1.2.3.4, 172.22.0.5", "9.9.9.9")
	f.Add("172.22.0.27:1", "junk,,  ,2001:db8::1", "")
	f.Add("[::ffff:172.22.0.27]:1", "::ffff:1.2.3.4", "x")
	r, err := clientip.New([]string{"172.22.0.0/16"})
	if err != nil {
		f.Fatal(err)
	}
	f.Fuzz(func(t *testing.T, remote, xff, xreal string) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = remote
		req.Header.Set("X-Forwarded-For", xff)
		req.Header.Set("X-Real-IP", xreal)
		a, err := r.ClientIP(req)
		if err != nil {
			return
		}
		if !a.IsValid() {
			t.Fatalf("invalid address for %q / %q", remote, xff)
		}
		if peer, perr := netip.ParseAddrPort(remote); perr == nil && !r.FromTrustedProxy(req) && a != peer.Addr().Unmap() {
			t.Fatalf("untrusted peer %q got %s from forwarding headers", remote, a)
		}
	})
}
