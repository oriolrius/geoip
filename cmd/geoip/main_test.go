package main

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/oriolrius/geoip/internal/testdb"
)

func TestParseConfigDefaultsAndEnv(t *testing.T) {
	t.Setenv("GEOIP_CORS_ORIGINS", "https://a.example")
	t.Setenv("GEOIP_RELOAD_INTERVAL", "30s")
	c, err := parseConfig([]string{"-listen", ":9999"}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if c.listen != ":9999" || c.corsOrigins != "https://a.example" || c.reload != 30*time.Second {
		t.Fatalf("config %+v", c)
	}
	if c.cityDB != "/data/GeoLite2-City.mmdb" || c.maxDBAge != 240*time.Hour {
		t.Fatalf("defaults %+v", c)
	}
}

func TestParseConfigErrors(t *testing.T) {
	for _, args := range [][]string{{"extra"}, {"-reload-interval", "0s"}, {"-nope"}} {
		if _, err := parseConfig(args, io.Discard); err == nil {
			t.Fatalf("%v accepted", args)
		}
	}
}

func TestSplit(t *testing.T) {
	if got := split(" a, ,b ,"); strings.Join(got, "|") != "a|b" {
		t.Fatalf("split: %q", got)
	}
}

func freePort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return l.Addr().String()
}

// Start the real server, ask it, check the health check, stop it.
func TestRunEndToEnd(t *testing.T) {
	dir := t.TempDir()
	addr, maddr := freePort(t), freePort(t)
	c, err := parseConfig([]string{
		"-listen", addr, "-metrics-listen", maddr,
		"-city-db", testdb.WriteCity(t, dir, "City.mmdb", time.Now().Unix()),
		"-asn-db", testdb.WriteASN(t, dir, "ASN.mmdb", time.Now().Unix()),
	}, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- run(ctx, c, slog.New(slog.DiscardHandler)) }()

	var resp *http.Response
	for i := 0; i < 100; i++ {
		resp, err = http.Get("http://" + addr + "/81.0.1.1")
		if err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if !strings.Contains(string(body), `"IsoCode":"ES"`) {
		t.Fatalf("answer %s", body)
	}
	if code := healthcheck(addr); code != 0 {
		t.Fatalf("healthcheck = %d", code)
	}
	if code := status(t, "http://"+addr+"/metrics"); code == http.StatusOK {
		t.Fatal("/metrics served on the public listener")
	}
	if code := status(t, "http://"+maddr+"/metrics"); code != http.StatusOK {
		t.Fatalf("metrics listener: %d", code)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no shutdown")
	}
	if code := healthcheck(addr); code != 1 {
		t.Fatalf("healthcheck after stop = %d", code)
	}
}

func status(t *testing.T, url string) int {
	t.Helper()
	resp, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}
