// Package clientip finds the address of the client that made a request.
//
// Forwarding headers are believed only when the TCP peer is a trusted proxy.
// X-Forwarded-For is read from the right: the first address that is not a
// trusted proxy is the client, so a client cannot forge it by sending its own
// header.
package clientip

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
)

// Resolver finds the client address of requests.
type Resolver struct {
	trusted []netip.Prefix
}

// New parses a list of trusted proxy networks ("10.0.0.0/8", "172.22.0.27").
func New(trusted []string) (*Resolver, error) {
	r := &Resolver{}
	for _, s := range trusted {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if !strings.Contains(s, "/") {
			a, err := netip.ParseAddr(s)
			if err != nil {
				return nil, fmt.Errorf("trusted proxy %q: %w", s, err)
			}
			s = netip.PrefixFrom(a, a.BitLen()).String()
		}
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return nil, fmt.Errorf("trusted proxy %q: %w", s, err)
		}
		r.trusted = append(r.trusted, p.Masked())
	}
	return r, nil
}

func (r *Resolver) isTrusted(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range r.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// ClientIP returns the client address of req.
func (r *Resolver) ClientIP(req *http.Request) (netip.Addr, error) {
	peer, err := netip.ParseAddrPort(req.RemoteAddr)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("remote address %q: %w", req.RemoteAddr, err)
	}
	addr := peer.Addr().Unmap()
	if !r.isTrusted(addr) {
		return addr, nil
	}
	// Walk X-Forwarded-For from the right, skipping trusted proxies.
	hops := forwardedFor(req.Header.Values("X-Forwarded-For"))
	for i := len(hops) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(hops[i])
		if err != nil {
			break // a broken hop: stop and use what we have
		}
		a = a.Unmap()
		if !r.isTrusted(a) {
			return a, nil
		}
		addr = a
	}
	if len(hops) == 0 {
		if v := strings.TrimSpace(req.Header.Get("X-Real-IP")); v != "" {
			if a, err := netip.ParseAddr(v); err == nil {
				return a.Unmap(), nil
			}
		}
	}
	return addr, nil
}

func forwardedFor(values []string) []string {
	var hops []string
	for _, v := range values {
		for _, h := range strings.Split(v, ",") {
			if h = strings.TrimSpace(h); h != "" {
				hops = append(hops, h)
			}
		}
	}
	return hops
}

// FromTrustedProxy reports whether req came straight from a trusted proxy,
// so its forwarding headers (X-Forwarded-Proto, X-Forwarded-For…) can be believed.
func (r *Resolver) FromTrustedProxy(req *http.Request) bool {
	peer, err := netip.ParseAddrPort(req.RemoteAddr)
	return err == nil && r.isTrusted(peer.Addr())
}
