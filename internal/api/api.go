// Package api is the HTTP interface of the geoip service.
package api

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/oschwald/geoip2-golang/v2"

	"github.com/oriolrius/geoip/internal/clientip"
	"github.com/oriolrius/geoip/internal/geodb"
)

// Options configures the HTTP handler.
type Options struct {
	City *geodb.Database // required
	ASN  *geodb.Database // optional

	Clients *clientip.Resolver

	// CORSOrigins lists the origins allowed to read answers from a browser.
	// "*" allows every origin. Empty = no CORS header.
	CORSOrigins []string

	// MaxAge is the Cache-Control max-age of answers about a given IP.
	MaxAge time.Duration

	// MaxDBAge makes /readyz fail when the City data is older than this.
	// 0 = no check.
	MaxDBAge time.Duration

	// Pretty indents JSON by default (a client can also ask with ?pretty).
	Pretty bool

	// PublicURL is the base URL shown on the usage page (e.g. https://geoip.example.com).
	// Empty = taken from the request.
	PublicURL string

	Version string
	Log     *slog.Logger
	Metrics *Metrics
	// MetricsRoute serves /metrics on this handler. Leave it false when the
	// metrics have their own listener (they would be public otherwise).
	MetricsRoute bool
	Now          func() time.Time
}

type handler struct {
	Options
	anyOrigin bool
	origins   map[string]bool
}

// New returns the HTTP handler with every route.
func New(o Options) http.Handler {
	if o.Log == nil {
		o.Log = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	h := &handler{Options: o, origins: map[string]bool{}}
	for _, origin := range o.CORSOrigins {
		origin = strings.TrimSpace(origin)
		switch origin {
		case "":
		case "*":
			h.anyOrigin = true
		default:
			h.origins[strings.TrimRight(origin, "/")] = true
		}
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", h.healthz)
	mux.HandleFunc("GET /readyz", h.readyz)
	mux.HandleFunc("GET /version", h.version)
	mux.HandleFunc("GET /robots.txt", robots)
	if o.Metrics != nil && o.MetricsRoute {
		mux.Handle("GET /metrics", o.Metrics.Handler())
	}
	mux.HandleFunc("GET /me", h.legacyMe)
	mux.HandleFunc("GET /v2/me", h.v2Me)
	mux.HandleFunc("GET /v2/{ip}", h.v2IP)
	mux.HandleFunc("GET /{ip}", h.legacyIP)
	mux.HandleFunc("GET /{$}", h.root) // usage page; "/?ip=…" = legacy lookup
	mux.HandleFunc("GET /llms.txt", h.home)
	return h.wrap(mux)
}

// wrap adds the headers every answer has, CORS, the method filter and
// metrics.
func (h *handler) wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := h.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		hdr := rec.Header()
		hdr.Set("X-Content-Type-Options", "nosniff")
		hdr.Set("Referrer-Policy", "no-referrer")
		hdr.Add("Vary", "Origin")
		h.cors(hdr, r)

		switch r.Method {
		case http.MethodGet, http.MethodHead:
			next.ServeHTTP(rec, r)
		case http.MethodOptions:
			hdr.Set("Allow", "GET, HEAD, OPTIONS")
			rec.WriteHeader(http.StatusNoContent)
		default:
			hdr.Set("Allow", "GET, HEAD, OPTIONS")
			h.writeError(rec, r, http.StatusMethodNotAllowed, "method not allowed")
		}
		if h.Metrics != nil {
			h.Metrics.observe(route(r.URL.Path), rec.status, h.Now().Sub(start))
		}
	})
}

func (h *handler) cors(hdr http.Header, r *http.Request) {
	origin := r.Header.Get("Origin")
	switch {
	case h.anyOrigin:
		hdr.Set("Access-Control-Allow-Origin", "*")
	case origin != "" && h.origins[origin]:
		hdr.Set("Access-Control-Allow-Origin", origin)
	default:
		return
	}
	if r.Method == http.MethodOptions {
		hdr.Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
		hdr.Set("Access-Control-Max-Age", "86400")
	}
}

// route groups paths for metrics, so IP addresses do not become labels.
func route(p string) string {
	switch {
	case p == "/":
		return "/"
	case p == "/me", p == "/v2/me", p == "/healthz", p == "/readyz", p == "/version", p == "/metrics", p == "/robots.txt", p == "/llms.txt":
		return p
	case strings.HasPrefix(p, "/v2/"):
		return "/v2/{ip}"
	default:
		return "/{ip}"
	}
}

func (h *handler) pretty(r *http.Request) bool {
	if v, ok := r.URL.Query()["pretty"]; ok {
		if len(v) == 0 || v[0] == "" {
			return true
		}
		b, err := strconv.ParseBool(v[0])
		return err == nil && b
	}
	return h.Pretty
}

func (h *handler) writeJSON(w http.ResponseWriter, r *http.Request, status int, v any) {
	var (
		body []byte
		err  error
	)
	if h.pretty(r) {
		body, err = json.MarshalIndent(v, "", "  ")
	} else {
		body, err = json.Marshal(v)
	}
	if err != nil {
		h.Log.Error("encode answer", "error", err)
		http.Error(w, `{"Error":"internal error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(append(body, '\n'))
	}
}

func (h *handler) writeError(w http.ResponseWriter, r *http.Request, status int, msg string) {
	w.Header().Set("Cache-Control", "no-store")
	if strings.HasPrefix(r.URL.Path, "/v2/") {
		h.writeJSON(w, r, status, v2Error{Error: msg})
		return
	}
	h.writeJSON(w, r, status, legacyResponse{Error: msg})
}

// parseIP reads the IP of /{ip}, /v2/{ip} or ?ip=.
func parseIP(r *http.Request) (netip.Addr, bool) {
	s := r.PathValue("ip")
	if s == "" {
		s = r.URL.Query().Get("ip")
	}
	a, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil || a.Zone() != "" {
		return netip.Addr{}, false
	}
	return a.Unmap(), true
}

func (h *handler) lookupCity(a netip.Addr) (*geoip2.City, error) {
	s := h.City.Current()
	if s == nil {
		return nil, geodb.ErrNotLoaded
	}
	return s.Reader.City(a)
}

func (h *handler) lookupASN(a netip.Addr) (*geoip2.ASN, error) {
	if h.ASN == nil {
		return nil, nil
	}
	s := h.ASN.Current()
	if s == nil {
		return nil, geodb.ErrNotLoaded
	}
	return s.Reader.ASN(a)
}

func (h *handler) lookupFailed(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, geodb.ErrNotLoaded) {
		h.writeError(w, r, http.StatusServiceUnavailable, "database not loaded")
		return
	}
	h.Log.Error("lookup", "error", err)
	h.writeError(w, r, http.StatusInternalServerError, "lookup failed")
}

func (h *handler) cacheFor(w http.ResponseWriter) {
	if h.MaxAge > 0 {
		w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(int(h.MaxAge.Seconds())))
	}
	if s := h.City.Current(); s != nil {
		w.Header().Set("Last-Modified", s.Built.Format(http.TimeFormat))
	}
}

func (h *handler) legacyIP(w http.ResponseWriter, r *http.Request) {
	a, ok := parseIP(r)
	if !ok {
		h.writeError(w, r, http.StatusBadRequest, "unable to decode ip")
		return
	}
	c, err := h.lookupCity(a)
	if err != nil {
		h.lookupFailed(w, r, err)
		return
	}
	h.cacheFor(w)
	h.writeJSON(w, r, http.StatusOK, legacyResponse{Data: toLegacy(c)})
}

func (h *handler) clientIP(w http.ResponseWriter, r *http.Request) (netip.Addr, bool) {
	a, err := h.Clients.ClientIP(r)
	if err != nil {
		h.Log.Warn("client address", "error", err)
		h.writeError(w, r, http.StatusBadRequest, "unable to find the client ip")
		return netip.Addr{}, false
	}
	// The answer depends on who asks: never share it in a cache.
	w.Header().Set("Cache-Control", "private, no-store")
	return a, true
}

func (h *handler) legacyMe(w http.ResponseWriter, r *http.Request) {
	a, ok := h.clientIP(w, r)
	if !ok {
		return
	}
	c, err := h.lookupCity(a)
	if err != nil {
		h.lookupFailed(w, r, err)
		return
	}
	h.writeJSON(w, r, http.StatusOK, legacyResponse{IP: a.String(), Data: toLegacy(c)})
}

// v2Response is the current answer: MaxMind's own snake_case field names, only
// the fields that have data, and the ASN when that database is loaded.
type v2Response struct {
	IP   string       `json:"ip"`
	City *geoip2.City `json:"city,omitempty"`
	ASN  *v2ASN       `json:"asn,omitempty"`
}

type v2ASN struct {
	Number       uint   `json:"number"`
	Organization string `json:"organization"`
	Network      string `json:"network,omitempty"`
}

type v2Error struct {
	Error string `json:"error"`
}

func (h *handler) v2(w http.ResponseWriter, r *http.Request, a netip.Addr) {
	c, err := h.lookupCity(a)
	if err != nil {
		h.lookupFailed(w, r, err)
		return
	}
	resp := v2Response{IP: a.String()}
	if c.HasData() {
		resp.City = c
	}
	asn, err := h.lookupASN(a)
	if err != nil {
		h.lookupFailed(w, r, err)
		return
	}
	if asn != nil && asn.HasData() {
		resp.ASN = &v2ASN{Number: asn.AutonomousSystemNumber, Organization: asn.AutonomousSystemOrganization}
		if asn.Network.IsValid() {
			resp.ASN.Network = asn.Network.String()
		}
	}
	h.writeJSON(w, r, http.StatusOK, resp)
}

func (h *handler) v2IP(w http.ResponseWriter, r *http.Request) {
	a, ok := parseIP(r)
	if !ok {
		h.writeError(w, r, http.StatusBadRequest, "unable to decode ip")
		return
	}
	h.cacheFor(w)
	h.v2(w, r, a)
}

func (h *handler) v2Me(w http.ResponseWriter, r *http.Request) {
	a, ok := h.clientIP(w, r)
	if !ok {
		return
	}
	h.v2(w, r, a)
}

func (h *handler) healthz(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.writeJSON(w, r, http.StatusOK, map[string]string{"status": "ok"})
}

type dbStatus struct {
	Path     string    `json:"path"`
	Type     string    `json:"type,omitempty"`
	Built    time.Time `json:"built,omitzero"`
	LoadedAt time.Time `json:"loaded_at,omitzero"`
	AgeHours float64   `json:"age_hours,omitempty"`
	Loaded   bool      `json:"loaded"`
}

func status(db *geodb.Database, now time.Time) dbStatus {
	st := dbStatus{Path: db.Path()}
	if s := db.Current(); s != nil {
		st.Loaded = true
		st.Type = s.Type
		st.Built = s.Built
		st.LoadedAt = s.LoadedAt
		st.AgeHours = float64(int(s.Age(now).Hours()*10)) / 10
	}
	return st
}

// readyz is 200 when the City database is loaded and, when MaxDBAge is set,
// not too old. Point a health check or an alert at it.
func (h *handler) readyz(w http.ResponseWriter, r *http.Request) {
	now := h.Now()
	body := map[string]any{"city": status(h.City, now)}
	code, problem := http.StatusOK, ""
	s := h.City.Current()
	switch {
	case s == nil:
		code, problem = http.StatusServiceUnavailable, "city database not loaded"
	case h.MaxDBAge > 0 && s.Age(now) > h.MaxDBAge:
		code, problem = http.StatusServiceUnavailable, "city database older than "+h.MaxDBAge.String()
	}
	if h.ASN != nil {
		body["asn"] = status(h.ASN, now)
	}
	if problem != "" {
		body["error"] = problem
		body["status"] = "unavailable"
	} else {
		body["status"] = "ok"
	}
	w.Header().Set("Cache-Control", "no-store")
	h.writeJSON(w, r, code, body)
}

func (h *handler) version(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.writeJSON(w, r, http.StatusOK, map[string]string{"version": h.Version})
}

func robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	// The usage page may be indexed (and read by AI agents); the lookups may not.
	_, _ = w.Write([]byte("User-agent: *\nAllow: /$\nAllow: /llms.txt\nDisallow: /\n"))
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}
