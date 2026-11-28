// Package testdb writes small MaxMind-format databases for tests, so the
// repository never needs (or ships) real GeoLite2 data.
package testdb

import (
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/maxmind/mmdbwriter"
	"github.com/maxmind/mmdbwriter/mmdbtype"
)

func names(en, es string) mmdbtype.Map {
	m := mmdbtype.Map{"en": mmdbtype.String(en)}
	if es != "" {
		m["es"] = mmdbtype.String(es)
	}
	return m
}

func country(iso, en, es string, id uint32) mmdbtype.Map {
	return mmdbtype.Map{
		"geoname_id": mmdbtype.Uint32(id),
		"iso_code":   mmdbtype.String(iso),
		"names":      names(en, es),
	}
}

// Networks in the test City database.
const (
	BarcelonaNet = "81.0.0.0/16"    // ES, subdivision CT, city Barcelona
	MadridNet    = "81.1.0.0/16"    // ES, subdivision MD, no city
	BerlinNet    = "2a00:1450::/32" // DE, city Berlin (IPv6)
	CountryNet   = "8.8.0.0/16"     // US, country only, registered US
)

// WriteCity writes a City database with build time built (Unix) and returns
// its path inside dir.
func WriteCity(t testing.TB, dir, file string, built int64) string {
	t.Helper()
	tree, err := mmdbwriter.New(mmdbwriter.Options{
		DatabaseType: "GeoLite2-City", RecordSize: 28, BuildEpoch: built,
		Languages: []string{"en", "es"}, Description: map[string]string{"en": "geoip test City database"},
	})
	if err != nil {
		t.Fatal(err)
	}
	eu := mmdbtype.Map{"code": mmdbtype.String("EU"), "geoname_id": mmdbtype.Uint32(6255148), "names": names("Europe", "Europa")}
	es := country("ES", "Spain", "España", 2510769)
	insert := func(cidr string, v mmdbtype.Map) {
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			t.Fatal(err)
		}
		if err := tree.Insert(n, v); err != nil {
			t.Fatal(err)
		}
	}
	insert(BarcelonaNet, mmdbtype.Map{
		"city":               mmdbtype.Map{"geoname_id": mmdbtype.Uint32(3128760), "names": names("Barcelona", "Barcelona")},
		"continent":          eu,
		"country":            es,
		"registered_country": es,
		"location": mmdbtype.Map{
			"latitude": mmdbtype.Float64(41.3888), "longitude": mmdbtype.Float64(2.159),
			"time_zone": mmdbtype.String("Europe/Madrid"), "accuracy_radius": mmdbtype.Uint16(20),
		},
		"postal":       mmdbtype.Map{"code": mmdbtype.String("08001")},
		"subdivisions": mmdbtype.Slice{country("CT", "Catalonia", "Cataluña", 3336901), country("B", "Barcelona", "", 3128759)},
	})
	insert(MadridNet, mmdbtype.Map{
		"continent": eu, "country": es, "registered_country": es,
		"subdivisions": mmdbtype.Slice{country("MD", "Madrid", "Madrid", 3117732)},
	})
	insert(BerlinNet, mmdbtype.Map{
		"city":               mmdbtype.Map{"geoname_id": mmdbtype.Uint32(2950159), "names": names("Berlin", "Berlín")},
		"continent":          eu,
		"country":            country("DE", "Germany", "Alemania", 2921044),
		"registered_country": country("DE", "Germany", "Alemania", 2921044),
		"location":           mmdbtype.Map{"time_zone": mmdbtype.String("Europe/Berlin")},
	})
	us := country("US", "United States", "Estados Unidos", 6252001)
	insert(CountryNet, mmdbtype.Map{
		"continent": mmdbtype.Map{"code": mmdbtype.String("NA"), "geoname_id": mmdbtype.Uint32(6255149), "names": names("North America", "Norteamérica")},
		"country":   us, "registered_country": us,
	})
	return write(t, tree, dir, file)
}

// WriteASN writes an ASN database and returns its path inside dir.
func WriteASN(t testing.TB, dir, file string, built int64) string {
	t.Helper()
	tree, err := mmdbwriter.New(mmdbwriter.Options{DatabaseType: "GeoLite2-ASN", RecordSize: 24, BuildEpoch: built})
	if err != nil {
		t.Fatal(err)
	}
	_, n, _ := net.ParseCIDR(CountryNet)
	if err := tree.Insert(n, mmdbtype.Map{
		"autonomous_system_number":       mmdbtype.Uint32(15169),
		"autonomous_system_organization": mmdbtype.String("GOOGLE"),
	}); err != nil {
		t.Fatal(err)
	}
	return write(t, tree, dir, file)
}

// write writes to a temporary file and renames it, like geoipupdate does.
func write(t testing.TB, tree *mmdbwriter.Tree, dir, file string) string {
	t.Helper()
	path := filepath.Join(dir, file)
	tmp, err := os.CreateTemp(dir, file+".tmp*")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tree.WriteTo(tmp); err != nil {
		t.Fatal(err)
	}
	if err := tmp.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		t.Fatal(err)
	}
	return path
}
