package api_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/oriolrius/geoip/internal/api"
	"github.com/oriolrius/geoip/internal/clientip"
	"github.com/oriolrius/geoip/internal/geodb"
	"github.com/oriolrius/geoip/internal/testdb"
)

const built = 1_764_000_000 // 2025-11-24

type fixture struct {
	h    http.Handler
	city *geodb.Database
}

func newFixture(t testing.TB, mod func(*api.Options)) fixture {
	t.Helper()
	dir := t.TempDir()
	city := geodb.New(testdb.WriteCity(t, dir, "City.mmdb", built), "City")
	asn := geodb.New(testdb.WriteASN(t, dir, "ASN.mmdb", built), "ASN")
	m := api.NewMetrics()
	m.Track(city)
	m.Track(asn)
	for _, db := range []*geodb.Database{city, asn} {
		if _, err := db.Load(); err != nil {
			t.Fatal(err)
		}
	}
	clients, err := clientip.New([]string{"172.22.0.0/16"})
	if err != nil {
		t.Fatal(err)
	}
	o := api.Options{
		City: city, ASN: asn, Clients: clients, MaxAge: time.Hour, MaxDBAge: 240 * time.Hour,
		Version: "test", Log: slog.New(slog.DiscardHandler), Metrics: m, MetricsRoute: true,
		Now: func() time.Time { return time.Unix(built, 0).Add(48 * time.Hour) },
	}
	if mod != nil {
		mod(&o)
	}
	return fixture{h: api.New(o), city: city}
}

func (f fixture) do(t *testing.T, method, target string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	req.RemoteAddr = "203.0.113.50:1234"
	for k, v := range hdr {
		if k == "RemoteAddr" {
			req.RemoteAddr = v
			continue
		}
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("bad JSON %q: %v", rec.Body.String(), err)
	}
	return m
}

func get(m any, path ...string) any {
	for _, p := range path {
		mm, ok := m.(map[string]any)
		if !ok {
			return nil
		}
		m = mm[p]
	}
	return m
}

// keys lists every JSON path of v, like ".Data.Country.IsoCode"; the content
// of "Names" objects is not listed.
func keys(v any, prefix string, out map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		if strings.HasSuffix(prefix, "Names") {
			return
		}
		for k, val := range x {
			out[prefix+"."+k] = true
			keys(val, prefix+"."+k, out)
		}
	case []any:
		for _, val := range x {
			keys(val, prefix+"[]", out)
		}
	}
}

// The JSON paths of a klauspost/geoip-service answer (captured from the
// running service), which the legacy routes must keep.
var legacySchema = []string{
	".Data", ".Data.City", ".Data.City.GeoNameID", ".Data.City.Names", ".Data.Continent", ".Data.Continent.Code",
	".Data.Continent.GeoNameID", ".Data.Continent.Names", ".Data.Country", ".Data.Country.GeoNameID",
	".Data.Country.IsoCode", ".Data.Country.Names", ".Data.Location", ".Data.Location.Latitude",
	".Data.Location.Longitude", ".Data.Location.MetroCode", ".Data.Location.TimeZone", ".Data.Postal",
	".Data.Postal.Code", ".Data.RegisteredCountry", ".Data.RegisteredCountry.GeoNameID",
	".Data.RegisteredCountry.IsoCode", ".Data.RegisteredCountry.Names", ".Data.RepresentedCountry",
	".Data.RepresentedCountry.GeoNameID", ".Data.RepresentedCountry.IsoCode", ".Data.RepresentedCountry.Names",
	".Data.RepresentedCountry.Type", ".Data.Subdivisions", ".Data.Subdivisions[].GeoNameID",
	".Data.Subdivisions[].IsoCode", ".Data.Subdivisions[].Names", ".Data.Traits", ".Data.Traits.IsAnonymousProxy",
	".Data.Traits.IsSatelliteProvider",
}

func TestLegacySchemaCompatible(t *testing.T) {
	f := newFixture(t, nil)
	rec := f.do(t, "GET", "/81.0.1.1", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d %s", rec.Code, rec.Body)
	}
	got := map[string]bool{}
	keys(decode(t, rec), "", got)
	var gotList []string
	for k := range got {
		gotList = append(gotList, k)
	}
	sort.Strings(gotList)
	want := append([]string(nil), legacySchema...)
	sort.Strings(want)
	if strings.Join(gotList, "\n") != strings.Join(want, "\n") {
		t.Fatalf("schema differs\n got: %v\nwant: %v", gotList, want)
	}
}

func TestLegacyLookup(t *testing.T) {
	f := newFixture(t, nil)
	for _, target := range []string{"/81.0.1.1", "/?ip=81.0.1.1", "/::ffff:81.0.1.1"} {
		rec := f.do(t, "GET", target, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", target, rec.Code)
		}
		m := decode(t, rec)
		if got := get(m, "Data", "Country", "IsoCode"); got != "ES" {
			t.Fatalf("%s: country %v", target, got)
		}
		subs, _ := get(m, "Data", "Subdivisions").([]any)
		if len(subs) != 2 || get(subs[0], "IsoCode") != "CT" {
			t.Fatalf("%s: subdivisions %v", target, subs)
		}
		if get(m, "Data", "City", "Names", "es") != "Barcelona" {
			t.Fatalf("%s: city names %v", target, get(m, "Data", "City", "Names"))
		}
		if _, ok := m["IP"]; ok {
			t.Fatalf("%s: legacy /{ip} answer must not have IP", target)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=3600" {
			t.Fatalf("Cache-Control %q", cc)
		}
		if rec.Header().Get("Last-Modified") == "" {
			t.Fatal("no Last-Modified")
		}
	}
}

func TestLegacyUnknownIPHasEmptyRecord(t *testing.T) {
	f := newFixture(t, nil)
	m := decode(t, f.do(t, "GET", "/127.0.0.1", nil))
	if get(m, "Data", "Country", "IsoCode") != "" || get(m, "Data", "City", "Names") != nil {
		t.Fatalf("unexpected data %v", m)
	}
	if subs := get(m, "Data", "Subdivisions"); subs != nil {
		t.Fatalf("subdivisions %v, want null", subs)
	}
}

func TestBadIP(t *testing.T) {
	f := newFixture(t, nil)
	for _, target := range []string{"/bad", "/?ip=", "/?ip=bad", "/fe80::1%25eth0", "/v2/bad"} {
		rec := f.do(t, "GET", target, nil)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: status %d", target, rec.Code)
		}
		m := decode(t, rec)
		if _, ok := m["Data"]; ok {
			t.Fatalf("%s: error answer with Data", target)
		}
		if m["Error"] != "unable to decode ip" && m["error"] != "unable to decode ip" {
			t.Fatalf("%s: %v", target, m)
		}
	}
}

func TestMe(t *testing.T) {
	f := newFixture(t, nil)
	rec := f.do(t, "GET", "/me", map[string]string{"RemoteAddr": "172.22.0.27:5555", "X-Forwarded-For": "6.6.6.6, 81.0.9.9"})
	m := decode(t, rec)
	if m["IP"] != "81.0.9.9" || get(m, "Data", "Country", "IsoCode") != "ES" {
		t.Fatalf("me: %v", m)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "private, no-store" {
		t.Fatalf("Cache-Control %q", cc)
	}
	// An untrusted peer cannot choose the address with a header.
	m = decode(t, f.do(t, "GET", "/me", map[string]string{"X-Forwarded-For": "81.0.9.9"}))
	if m["IP"] != "203.0.113.50" {
		t.Fatalf("forged header used: %v", m["IP"])
	}
}

func TestV2(t *testing.T) {
	f := newFixture(t, nil)
	m := decode(t, f.do(t, "GET", "/v2/8.8.8.8", nil))
	if m["ip"] != "8.8.8.8" || get(m, "city", "country", "iso_code") != "US" {
		t.Fatalf("v2: %v", m)
	}
	if get(m, "asn", "number") != float64(15169) || get(m, "asn", "organization") != "GOOGLE" || get(m, "asn", "network") != "8.8.0.0/16" {
		t.Fatalf("asn: %v", m["asn"])
	}
	// No data: no "city", no "asn".
	m = decode(t, f.do(t, "GET", "/v2/127.0.0.1", nil))
	if _, ok := m["city"]; ok {
		t.Fatalf("empty city present: %v", m)
	}
	if _, ok := m["asn"]; ok {
		t.Fatalf("empty asn present: %v", m)
	}
	m = decode(t, f.do(t, "GET", "/v2/me", map[string]string{"RemoteAddr": "172.22.0.1:1", "X-Real-IP": "2a00:1450::1"}))
	if m["ip"] != "2a00:1450::1" || get(m, "city", "city", "names", "en") != "Berlin" {
		t.Fatalf("v2/me: %v", m)
	}
}

func TestCORS(t *testing.T) {
	f := newFixture(t, func(o *api.Options) { o.CORSOrigins = []string{"https://a.example", "https://b.example/"} })
	rec := f.do(t, "GET", "/81.0.1.1", map[string]string{"Origin": "https://b.example"})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://b.example" {
		t.Fatalf("allowed origin: %q", got)
	}
	rec = f.do(t, "GET", "/81.0.1.1", map[string]string{"Origin": "https://evil.example"})
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("other origin got %q", got)
	}
	rec = f.do(t, "OPTIONS", "/81.0.1.1", map[string]string{"Origin": "https://a.example"})
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Methods") == "" {
		t.Fatalf("preflight: %d %v", rec.Code, rec.Header())
	}

	f = newFixture(t, func(o *api.Options) { o.CORSOrigins = []string{"*"} })
	if got := f.do(t, "GET", "/81.0.1.1", nil).Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("wildcard: %q", got)
	}
}

func TestMethodsAndHeaders(t *testing.T) {
	f := newFixture(t, nil)
	rec := f.do(t, "POST", "/81.0.1.1", nil)
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") == "" {
		t.Fatalf("POST: %d", rec.Code)
	}
	rec = f.do(t, "HEAD", "/81.0.1.1", nil)
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("HEAD: %d body %d", rec.Code, rec.Body.Len())
	}
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("no nosniff")
	}
}

func TestPretty(t *testing.T) {
	f := newFixture(t, nil)
	if body := f.do(t, "GET", "/81.0.1.1", nil).Body.String(); strings.Contains(body, "\n  ") {
		t.Fatal("compact expected")
	}
	if body := f.do(t, "GET", "/81.0.1.1?pretty", nil).Body.String(); !strings.Contains(body, "\n  ") {
		t.Fatal("pretty expected")
	}
	f = newFixture(t, func(o *api.Options) { o.Pretty = true })
	if body := f.do(t, "GET", "/81.0.1.1?pretty=false", nil).Body.String(); strings.Contains(body, "\n  ") {
		t.Fatal("pretty=false ignored")
	}
}

func TestReadyz(t *testing.T) {
	f := newFixture(t, nil)
	rec := f.do(t, "GET", "/readyz", nil)
	m := decode(t, rec)
	if rec.Code != http.StatusOK || m["status"] != "ok" || get(m, "city", "age_hours") != float64(48) {
		t.Fatalf("readyz: %d %v", rec.Code, m)
	}
	f = newFixture(t, func(o *api.Options) { o.MaxDBAge = 24 * time.Hour })
	if rec := f.do(t, "GET", "/readyz", nil); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("old data: %d", rec.Code)
	}
}

func TestNotLoaded(t *testing.T) {
	clients, _ := clientip.New(nil)
	h := api.New(api.Options{City: geodb.New("/nonexistent.mmdb", "City"), Clients: clients, Log: slog.New(slog.DiscardHandler)})
	for target, want := range map[string]int{"/81.0.1.1": 503, "/v2/81.0.1.1": 503, "/readyz": 503, "/healthz": 200} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("%s: %d, want %d", target, rec.Code, want)
		}
	}
}

func TestMetricsAndMisc(t *testing.T) {
	f := newFixture(t, nil)
	f.do(t, "GET", "/81.0.1.1", nil)
	rec := f.do(t, "GET", "/metrics", nil)
	body, _ := io.ReadAll(rec.Body)
	for _, want := range []string{
		`geoip_http_requests_total{code="200",route="/{ip}"} 1`,
		`geoip_database_build_timestamp_seconds{kind="City"} 1.764e+09`,
		`geoip_database_loads_total{kind="ASN"} 1`,
	} {
		if !strings.Contains(string(body), want) {
			t.Fatalf("metrics: no %q", want)
		}
	}
	if m := decode(t, f.do(t, "GET", "/version", nil)); m["version"] != "test" {
		t.Fatalf("version %v", m)
	}
	if rec := f.do(t, "GET", "/robots.txt", nil); !strings.Contains(rec.Body.String(), "Disallow: /") {
		t.Fatal("robots.txt")
	}
}

func TestMetricsRouteOff(t *testing.T) {
	f := newFixture(t, func(o *api.Options) { o.MetricsRoute = false })
	rec := f.do(t, http.MethodGet, "/metrics", nil)
	if rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "geoip_http_requests_total") {
		t.Fatalf("/metrics served on the API handler: %d", rec.Code)
	}
}
