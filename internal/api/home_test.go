package api_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/oriolrius/geoip/internal/api"
)

const footer = "https://oriolrius.cat"

func TestHomeFormats(t *testing.T) {
	f := newFixture(t, nil)
	cases := []struct {
		name, target, accept, wantType string
	}{
		{"curl (no Accept)", "/", "", "text/markdown"},
		{"curl */*", "/", "*/*", "text/markdown"},
		{"browser", "/", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8", "text/html"},
		{"AI agent", "/", "text/markdown, text/html, */*", "text/markdown"},
		{"html preferred over markdown", "/", "text/html, text/markdown;q=0.5", "text/html"},
		{"markdown with higher q", "/", "text/html;q=0.8, text/markdown", "text/markdown"},
		{"plain text client", "/", "text/plain", "text/markdown"},
		{"format=html wins", "/?format=html", "", "text/html"},
		{"format=md wins", "/?format=md", "text/html", "text/markdown"},
		{"llms.txt", "/llms.txt", "text/html", "text/markdown"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			hdr := map[string]string{}
			if c.accept != "" {
				hdr["Accept"] = c.accept
			}
			rec := f.do(t, http.MethodGet, c.target, hdr)
			if rec.Code != http.StatusOK {
				t.Fatalf("status %d", rec.Code)
			}
			if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, c.wantType) {
				t.Fatalf("Content-Type %q, want %s", ct, c.wantType)
			}
			body := rec.Body.String()
			if !strings.Contains(body, footer) || !strings.Contains(body, "Oriol Rius") {
				t.Fatal("no author footer")
			}
			if !strings.Contains(body, "/v2/8.8.8.8") {
				t.Fatal("no usage example")
			}
			if c.wantType == "text/html" && rec.Header().Get("Content-Security-Policy") == "" {
				t.Fatal("HTML without CSP")
			}
			if cc := rec.Header().Get("Cache-Control"); cc != "private, no-store" {
				t.Fatalf("Cache-Control %q", cc)
			}
		})
	}
}

func TestHomeBaseURL(t *testing.T) {
	f := newFixture(t, nil)
	get := func(host, remote, proto string) string {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Host = host
		req.RemoteAddr = remote
		if proto != "" {
			req.Header.Set("X-Forwarded-Proto", proto)
		}
		rec := httptest.NewRecorder()
		f.h.ServeHTTP(rec, req)
		return rec.Body.String()
	}
	if b := get("geo.example.com", "172.22.0.27:1", "https"); !strings.Contains(b, "curl https://geo.example.com/v2/8.8.8.8") {
		t.Fatalf("trusted proxy https: %s", firstLine(b))
	}
	if b := get("geo.example.com", "203.0.113.1:1", "https"); !strings.Contains(b, "curl http://geo.example.com/v2/") {
		t.Fatal("X-Forwarded-Proto believed from an untrusted peer")
	}
	if b := get("evil.example/<script>", "203.0.113.1:1", ""); strings.Contains(b, "<script>") || !strings.Contains(b, "http://localhost/") {
		t.Fatal("bad Host printed back")
	}

	f = newFixture(t, func(o *api.Options) { o.PublicURL = "https://geoip.example.com/" })
	if b := get("other", "203.0.113.1:1", ""); !strings.Contains(b, "curl https://geoip.example.com/v2/me") || !strings.HasPrefix(b, "# geoip.example.com") {
		t.Fatalf("PublicURL ignored: %s", firstLine(b))
	}
}

func TestHomeShowsCaller(t *testing.T) {
	f := newFixture(t, nil)
	body := f.do(t, http.MethodGet, "/", map[string]string{"RemoteAddr": "172.22.0.27:1", "X-Forwarded-For": "81.0.9.9"}).Body.String()
	if !strings.Contains(body, "Your address: `81.0.9.9` (Spain, ES)") {
		t.Fatalf("caller line missing:\n%s", body)
	}
	body = f.do(t, http.MethodGet, "/", map[string]string{"RemoteAddr": "10.1.2.3:1"}).Body.String()
	if strings.Contains(body, "Your address") {
		t.Fatal("private address shown")
	}
	if !strings.Contains(body, "build 2025-11-24, 2 days old") {
		t.Fatalf("database line: %s", body[:200])
	}
}

func TestLegacyQueryStillWorks(t *testing.T) {
	f := newFixture(t, nil)
	m := decode(t, f.do(t, http.MethodGet, "/?ip=81.0.1.1", map[string]string{"Accept": "text/html"}))
	if get(m, "Data", "Country", "IsoCode") != "ES" {
		t.Fatalf("legacy ?ip=: %v", m)
	}
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i > 0 {
		return s[:i]
	}
	return s
}
