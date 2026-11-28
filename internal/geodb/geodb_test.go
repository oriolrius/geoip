package geodb_test

import (
	"log/slog"
	"net/netip"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/oriolrius/geoip/internal/geodb"
	"github.com/oriolrius/geoip/internal/testdb"
)

func TestLoadAndReloadOnChange(t *testing.T) {
	dir := t.TempDir()
	path := testdb.WriteCity(t, dir, "City.mmdb", 1_700_000_000)

	db := geodb.New(path, "City")
	var reloads int
	db.OnReload = func(*geodb.Database, *geodb.Snapshot) { reloads++ }

	changed, err := db.Load()
	if err != nil || !changed {
		t.Fatalf("first load: changed=%v err=%v", changed, err)
	}
	first := db.Current()
	if first.Type != "GeoLite2-City" || first.Built.Unix() != 1_700_000_000 {
		t.Fatalf("metadata: %+v", first)
	}

	// Same file: no reload.
	if changed, err := db.Load(); err != nil || changed {
		t.Fatalf("unchanged file reloaded: changed=%v err=%v", changed, err)
	}

	// A new file renamed over the old one (what geoipupdate does).
	testdb.WriteCity(t, dir, "City.mmdb", 1_800_000_000)
	if changed, err := db.Load(); err != nil || !changed {
		t.Fatalf("new file not loaded: changed=%v err=%v", changed, err)
	}
	if got := db.Current().Built.Unix(); got != 1_800_000_000 {
		t.Fatalf("built = %d, want new build", got)
	}
	if reloads != 2 {
		t.Fatalf("reloads = %d, want 2", reloads)
	}

	// The old snapshot is still usable after the swap.
	if _, err := first.Reader.City(netip.MustParseAddr("81.0.1.1")); err != nil {
		t.Fatalf("old snapshot lookup: %v", err)
	}
}

func TestBadFileKeepsPreviousVersion(t *testing.T) {
	dir := t.TempDir()
	path := testdb.WriteCity(t, dir, "City.mmdb", 1_700_000_000)
	db := geodb.New(path, "City")
	var errs int
	db.OnError = func(*geodb.Database, error) { errs++ }
	if _, err := db.Load(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "City.mmdb"), []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Load(); err == nil {
		t.Fatal("broken file accepted")
	}
	if db.Current() == nil || db.Current().Built.Unix() != 1_700_000_000 {
		t.Fatal("previous version not kept")
	}
	if errs != 1 {
		t.Fatalf("errors = %d, want 1", errs)
	}
}

func TestWrongDatabaseType(t *testing.T) {
	dir := t.TempDir()
	path := testdb.WriteASN(t, dir, "ASN.mmdb", 1_700_000_000)
	if _, err := geodb.New(path, "City").Load(); err == nil {
		t.Fatal("ASN database accepted as City")
	}
}

func TestMissingFile(t *testing.T) {
	db := geodb.New(filepath.Join(t.TempDir(), "none.mmdb"), "City")
	if _, err := db.Load(); err == nil {
		t.Fatal("missing file: no error")
	}
	if db.Current() != nil {
		t.Fatal("snapshot without a file")
	}
}

func TestWatchPicksUpNewFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "City.mmdb")
	db := geodb.New(path, "City")
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(1)
	go func() { defer wg.Done(); geodb.Watch(stop, 10*time.Millisecond, discard(), db) }()
	defer func() { close(stop); wg.Wait() }()

	testdb.WriteCity(t, dir, "City.mmdb", 1_700_000_000) // appears after start
	deadline := time.Now().Add(5 * time.Second)
	for db.Current() == nil {
		if time.Now().After(deadline) {
			t.Fatal("watcher did not load the new file")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// Many lookups while the file is replaced again and again: run with -race.
func TestConcurrentLookupsDuringReload(t *testing.T) {
	dir := t.TempDir()
	path := testdb.WriteCity(t, dir, "City.mmdb", 1)
	db := geodb.New(path, "City")
	if _, err := db.Load(); err != nil {
		t.Fatal(err)
	}
	ip := netip.MustParseAddr("81.0.1.1")
	var wg sync.WaitGroup
	done := make(chan struct{})
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-done:
					return
				default:
				}
				c, err := db.Current().Reader.City(ip)
				if err != nil || c.Country.ISOCode != "ES" {
					t.Errorf("lookup: %v %q", err, c.Country.ISOCode)
					return
				}
			}
		}()
	}
	for i := range 20 {
		testdb.WriteCity(t, dir, "City.mmdb", int64(i+2))
		if _, err := db.Load(); err != nil {
			t.Error(err)
		}
	}
	close(done)
	wg.Wait()
}

func discard() *slog.Logger { return slog.New(slog.DiscardHandler) }
