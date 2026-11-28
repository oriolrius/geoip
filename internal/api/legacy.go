package api

import "github.com/oschwald/geoip2-golang/v2"

// The legacy answer keeps the exact JSON of klauspost/geoip-service, so
// clients of that service work without a change: PascalCase field names,
// every field present, "Names" as an object or null.

type legacyResponse struct {
	IP    string      `json:",omitempty"`
	Data  *legacyCity `json:",omitempty"`
	Error string      `json:",omitempty"`
}

type legacyNamed struct {
	GeoNameID uint
	Names     map[string]string
}

type legacyContinent struct {
	Code      string
	GeoNameID uint
	Names     map[string]string
}

type legacyCountry struct {
	GeoNameID uint
	IsoCode   string
	Names     map[string]string
}

type legacyRepresented struct {
	GeoNameID uint
	IsoCode   string
	Names     map[string]string
	Type      string
}

type legacyLocation struct {
	Latitude  float64
	Longitude float64
	MetroCode uint
	TimeZone  string
}

type legacyPostal struct {
	Code string
}

type legacyTraits struct {
	IsAnonymousProxy    bool
	IsSatelliteProvider bool
}

type legacyCity struct {
	City               legacyNamed
	Continent          legacyContinent
	Country            legacyCountry
	Location           legacyLocation
	Postal             legacyPostal
	RegisteredCountry  legacyCountry
	RepresentedCountry legacyRepresented
	Subdivisions       []legacyCountry
	Traits             legacyTraits
}

func names(n geoip2.Names) map[string]string {
	if !n.HasData() {
		return nil
	}
	m := make(map[string]string, 8)
	add := func(k, v string) {
		if v != "" {
			m[k] = v
		}
	}
	add("de", n.German)
	add("en", n.English)
	add("es", n.Spanish)
	add("fr", n.French)
	add("ja", n.Japanese)
	add("pt-BR", n.BrazilianPortuguese)
	add("ru", n.Russian)
	add("zh-CN", n.SimplifiedChinese)
	return m
}

func country(c geoip2.CountryRecord) legacyCountry {
	return legacyCountry{GeoNameID: c.GeoNameID, IsoCode: c.ISOCode, Names: names(c.Names)}
}

func toLegacy(c *geoip2.City) *legacyCity {
	out := &legacyCity{
		City:      legacyNamed{GeoNameID: c.City.GeoNameID, Names: names(c.City.Names)},
		Continent: legacyContinent{Code: c.Continent.Code, GeoNameID: c.Continent.GeoNameID, Names: names(c.Continent.Names)},
		Country:   country(c.Country),
		Location: legacyLocation{
			MetroCode: c.Location.MetroCode, //nolint:staticcheck // kept for clients of the legacy API
			TimeZone:  c.Location.TimeZone,
		},
		Postal:            legacyPostal{Code: c.Postal.Code},
		RegisteredCountry: country(c.RegisteredCountry),
		RepresentedCountry: legacyRepresented{
			GeoNameID: c.RepresentedCountry.GeoNameID,
			IsoCode:   c.RepresentedCountry.ISOCode,
			Names:     names(c.RepresentedCountry.Names),
			Type:      c.RepresentedCountry.Type,
		},
	}
	if c.Location.Latitude != nil {
		out.Location.Latitude = *c.Location.Latitude
	}
	if c.Location.Longitude != nil {
		out.Location.Longitude = *c.Location.Longitude
	}
	for _, s := range c.Subdivisions {
		out.Subdivisions = append(out.Subdivisions, legacyCountry{GeoNameID: s.GeoNameID, IsoCode: s.ISOCode, Names: names(s.Names)})
	}
	return out
}
