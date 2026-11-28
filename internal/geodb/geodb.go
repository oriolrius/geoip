// Package geodb holds MaxMind-format databases in memory and reloads them
// when the files on disk change.
//
// The files are read fully into memory (not memory-mapped). A reload builds a
// new reader and swaps an atomic pointer; the old reader stays valid for any
// lookup still using it and is freed by the garbage collector. So a reload can
// never unmap memory under a running lookup.
package geodb

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/oschwald/geoip2-golang/v2"
)

// ErrNotLoaded is returned when a lookup needs a database that is not loaded.
var ErrNotLoaded = errors.New("database not loaded")

// Snapshot is one loaded version of a database file.
type Snapshot struct {
	Reader   *geoip2.Reader
	Type     string    // database_type from the metadata, e.g. "GeoLite2-City"
	Built    time.Time // build_epoch from the metadata
	LoadedAt time.Time
	Path     string
	sig      fileSig
}

// Age returns how old the data is, from its build time.
func (s *Snapshot) Age(now time.Time) time.Duration { return now.Sub(s.Built) }

type fileSig struct {
	size  int64
	mtime time.Time
	inode uint64
}

func statSig(path string) (fileSig, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return fileSig{}, err
	}
	sig := fileSig{size: fi.Size(), mtime: fi.ModTime()}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		sig.inode = st.Ino
	}
	return sig, nil
}

// Database is one database file (for example the City database) that can be
// reloaded. It is safe for concurrent use.
type Database struct {
	path     string
	wantType string // substring that database_type must contain ("City", "ASN"); "" = any
	cur      atomic.Pointer[Snapshot]

	// Hooks for metrics; nil = not used.
	OnReload func(db *Database, snap *Snapshot)
	OnError  func(db *Database, err error)
}

// New returns a Database for path. wantType is checked against the
// database_type metadata on every load (for example "City").
func New(path, wantType string) *Database {
	return &Database{path: path, wantType: wantType}
}

// Path returns the file path of the database.
func (d *Database) Path() string { return d.path }

// Kind returns the expected database kind ("City", "ASN").
func (d *Database) Kind() string { return d.wantType }

// Current returns the loaded snapshot, or nil.
func (d *Database) Current() *Snapshot { return d.cur.Load() }

// Load reads the file if it changed since the last load. It returns true when
// a new snapshot was installed. On error the previous snapshot stays in use.
func (d *Database) Load() (bool, error) {
	sig, err := statSig(d.path)
	if err != nil {
		return false, d.fail(fmt.Errorf("stat %s: %w", d.path, err))
	}
	if old := d.cur.Load(); old != nil && old.sig == sig {
		return false, nil
	}
	buf, err := os.ReadFile(d.path)
	if err != nil {
		return false, d.fail(fmt.Errorf("read %s: %w", d.path, err))
	}
	r, err := geoip2.OpenBytes(buf)
	if err != nil {
		return false, d.fail(fmt.Errorf("open %s: %w", d.path, err))
	}
	md := r.Metadata()
	if d.wantType != "" && !strings.Contains(md.DatabaseType, d.wantType) {
		_ = r.Close()
		return false, d.fail(fmt.Errorf("%s: database type %q is not a %s database", d.path, md.DatabaseType, d.wantType))
	}
	snap := &Snapshot{
		Reader:   r,
		Type:     md.DatabaseType,
		Built:    time.Unix(int64(md.BuildEpoch), 0).UTC(), //nolint:gosec // build epoch fits in int64
		LoadedAt: time.Now().UTC(),
		Path:     d.path,
		sig:      sig,
	}
	d.cur.Store(snap)
	if d.OnReload != nil {
		d.OnReload(d, snap)
	}
	return true, nil
}

func (d *Database) fail(err error) error {
	if d.OnError != nil {
		d.OnError(d, err)
	}
	return err
}

// Watch calls Load every interval until stop is closed. Errors are logged; the
// previous snapshot keeps serving.
func Watch(stop <-chan struct{}, interval time.Duration, log *slog.Logger, dbs ...*Database) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			for _, db := range dbs {
				changed, err := db.Load()
				switch {
				case err != nil:
					log.Error("database reload failed, keeping the previous version", "path", db.Path(), "error", err)
				case changed:
					s := db.Current()
					log.Info("database reloaded", "path", db.Path(), "type", s.Type, "built", s.Built)
				}
			}
		}
	}
}
