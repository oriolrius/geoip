// Command geoip serves MaxMind GeoIP2/GeoLite2 (or DB-IP Lite) City data as a
// small JSON HTTP API, and reloads the databases when they change on disk.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/oriolrius/geoip/internal/api"
	"github.com/oriolrius/geoip/internal/clientip"
	"github.com/oriolrius/geoip/internal/geodb"
)

// version is set at build time: -ldflags "-X main.version=v1.2.3".
var version = "dev"

type config struct {
	listen         string
	metricsListen  string
	publicURL      string
	cityDB         string
	asnDB          string
	reload         time.Duration
	maxDBAge       time.Duration
	maxAge         time.Duration
	corsOrigins    string
	trustedProxies string
	pretty         bool
	logFormat      string
	logLevel       string
	healthcheck    bool
	showVersion    bool
}

// env returns the value of GEOIP_<NAME> or def.
func env(name, def string) string {
	if v, ok := os.LookupEnv("GEOIP_" + name); ok {
		return v
	}
	return def
}

func envDuration(name string, def time.Duration) time.Duration {
	if v, ok := os.LookupEnv("GEOIP_" + name); ok {
		if d, err := time.ParseDuration(v); err == nil {
			return d
		}
		fmt.Fprintf(os.Stderr, "GEOIP_%s: bad duration %q, using %s\n", name, v, def)
	}
	return def
}

func envBool(name string, def bool) bool {
	if v, ok := os.LookupEnv("GEOIP_" + name); ok {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func parseConfig(args []string, out io.Writer) (config, error) {
	var c config
	fs := flag.NewFlagSet("geoip", flag.ContinueOnError)
	fs.SetOutput(out)
	fs.StringVar(&c.listen, "listen", env("LISTEN", ":8080"), "listen address (GEOIP_LISTEN)")
	fs.StringVar(&c.metricsListen, "metrics-listen", env("METRICS_LISTEN", ""), "serve /metrics only on this separate address (e.g. :9100), keeping it off the public port; empty = /metrics on -listen (GEOIP_METRICS_LISTEN)")
	fs.StringVar(&c.publicURL, "public-url", env("PUBLIC_URL", ""), "base URL shown on the usage page at / (e.g. https://geoip.example.com); empty = from the request (GEOIP_PUBLIC_URL)")
	fs.StringVar(&c.cityDB, "city-db", env("CITY_DB", "/data/GeoLite2-City.mmdb"), "City database, MaxMind format (GEOIP_CITY_DB)")
	fs.StringVar(&c.asnDB, "asn-db", env("ASN_DB", ""), "ASN database, optional (GEOIP_ASN_DB)")
	fs.DurationVar(&c.reload, "reload-interval", envDuration("RELOAD_INTERVAL", time.Minute), "how often to check the database files for changes (GEOIP_RELOAD_INTERVAL)")
	fs.DurationVar(&c.maxDBAge, "max-db-age", envDuration("MAX_DB_AGE", 240*time.Hour), "/readyz fails when the City data is older; 0 = off (GEOIP_MAX_DB_AGE)")
	fs.DurationVar(&c.maxAge, "cache-max-age", envDuration("CACHE_MAX_AGE", time.Hour), "Cache-Control max-age of answers about an IP; 0 = none (GEOIP_CACHE_MAX_AGE)")
	fs.StringVar(&c.corsOrigins, "cors-origins", env("CORS_ORIGINS", ""), `comma-separated browser origins allowed to read answers, or "*" (GEOIP_CORS_ORIGINS)`)
	fs.StringVar(&c.trustedProxies, "trusted-proxies", env("TRUSTED_PROXIES", ""), "comma-separated proxy addresses/networks whose X-Forwarded-For / X-Real-IP is believed, for /me (GEOIP_TRUSTED_PROXIES)")
	fs.BoolVar(&c.pretty, "pretty", envBool("PRETTY", false), "indent JSON answers (GEOIP_PRETTY)")
	fs.StringVar(&c.logFormat, "log-format", env("LOG_FORMAT", "json"), "log format: json or text (GEOIP_LOG_FORMAT)")
	fs.StringVar(&c.logLevel, "log-level", env("LOG_LEVEL", "info"), "log level: debug, info, warn, error (GEOIP_LOG_LEVEL)")
	fs.BoolVar(&c.healthcheck, "healthcheck", false, "query /healthz of the local server and exit 0 or 1 (for container health checks)")
	fs.BoolVar(&c.showVersion, "version", false, "print the version and exit")
	if err := fs.Parse(args); err != nil {
		return c, err
	}
	if fs.NArg() > 0 {
		return c, fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if c.reload <= 0 {
		return c, errors.New("reload-interval must be > 0")
	}
	return c, nil
}

func split(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func newLogger(format, level string) *slog.Logger {
	var lv slog.Level
	if err := lv.UnmarshalText([]byte(level)); err != nil {
		lv = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lv}
	if format == "text" {
		return slog.New(slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, opts))
}

// healthcheck asks the local server; used by HEALTHCHECK in images without a
// shell or curl.
func healthcheck(listen string) int {
	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		fmt.Fprintln(os.Stderr, "listen address:", err)
		return 1
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/healthz", nil)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthz:", resp.Status)
		return 1
	}
	return 0
}

func run(ctx context.Context, c config, log *slog.Logger) error {
	metrics := api.NewMetrics()
	city := geodb.New(c.cityDB, "City")
	metrics.Track(city)
	dbs := []*geodb.Database{city}
	var asn *geodb.Database
	if c.asnDB != "" {
		asn = geodb.New(c.asnDB, "ASN")
		metrics.Track(asn)
		dbs = append(dbs, asn)
	}
	// A missing database at start is not fatal: the watcher loads it when it
	// appears (for example on the first run of geoipupdate). Until then
	// lookups answer 503 and /readyz fails.
	for _, db := range dbs {
		if _, err := db.Load(); err != nil {
			log.Warn("database not loaded yet", "path", db.Path(), "error", err)
		} else {
			s := db.Current()
			log.Info("database loaded", "path", db.Path(), "type", s.Type, "built", s.Built)
		}
	}

	clients, err := clientip.New(split(c.trustedProxies))
	if err != nil {
		return err
	}

	handler := api.New(api.Options{
		City: city, ASN: asn, Clients: clients,
		CORSOrigins: split(c.corsOrigins),
		MaxAge:      c.maxAge, MaxDBAge: c.maxDBAge, Pretty: c.pretty,
		Version: version, Log: log, Metrics: metrics,
		MetricsRoute: c.metricsListen == "", PublicURL: c.publicURL,
	})
	servers := []*http.Server{newServer(c.listen, handler, log)}
	if c.metricsListen != "" {
		mux := http.NewServeMux()
		mux.Handle("GET /metrics", metrics.Handler())
		servers = append(servers, newServer(c.metricsListen, mux, log))
	}

	stop := make(chan struct{})
	go geodb.Watch(stop, c.reload, log, dbs...)
	defer close(stop)

	errc := make(chan error, len(servers))
	for i, srv := range servers {
		role := "api"
		if i > 0 {
			role = "metrics"
		}
		log.Info("listening", "role", role, "addr", srv.Addr, "version", version)
		go func() { errc <- srv.ListenAndServe() }()
	}
	var runErr error
	select {
	case runErr = <-errc:
	case <-ctx.Done():
		log.Info("shutting down")
	}
	sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, srv := range servers {
		if err := srv.Shutdown(sctx); err != nil && runErr == nil {
			runErr = err
		}
	}
	return runErr
}

func newServer(addr string, h http.Handler, log *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
}

func main() {
	c, err := parseConfig(os.Args[1:], os.Stderr)
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if c.showVersion {
		fmt.Println(version)
		return
	}
	if c.healthcheck {
		os.Exit(healthcheck(c.listen))
	}
	log := newLogger(c.logFormat, c.logLevel)
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err = run(ctx, c, log)
	cancel()
	if err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Error("server failed", "error", err)
		os.Exit(1)
	}
}
