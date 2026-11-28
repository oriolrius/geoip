package api_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

// FuzzHandler sends random paths, queries and headers: the handler must never
// panic and must answer one of the known status codes.
func FuzzHandler(f *testing.F) {
	for _, s := range []string{"/81.0.1.1", "/v2/2a00:1450::1", "/me", "/?ip=8.8.8.8", "/", "/llms.txt", "/%zz", "/v2/", "/::ffff:1.2.3.4"} {
		f.Add(s, "text/markdown, text/html", "1.2.3.4, 172.22.0.9")
	}
	fx := newFixture(f, nil)
	f.Fuzz(func(t *testing.T, target, accept, xff string) {
		u, err := url.ParseRequestURI(target)
		if err != nil {
			return
		}
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.URL = u
		req.RequestURI = ""
		req.RemoteAddr = "172.22.0.27:1"
		req.Header.Set("Accept", accept)
		req.Header.Set("X-Forwarded-For", xff)
		rec := httptest.NewRecorder()
		fx.h.ServeHTTP(rec, req)
		switch rec.Code {
		case 200, 301, 307, 308, 400, 404, 405:
		default:
			t.Fatalf("%q: unexpected status %d", target, rec.Code)
		}
	})
}
