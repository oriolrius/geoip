# {{.Host}} — where is an IP address?

A small JSON API: give it an IP address, get its country, region, city, time zone and network owner (ASN).
Data: MaxMind GeoLite2, updated automatically (build {{.Built}}{{if .Age}}, {{.Age}} old{{end}}).
{{- if .Me}}

Your address: `{{.Me}}`{{if .MeCountry}} ({{.MeCountry}}){{end}}.
{{- end}}

## Quick start

```bash
curl {{.Base}}/v2/8.8.8.8           # an address (IPv4 or IPv6)
curl {{.Base}}/v2/me                # your own address
curl "{{.Base}}/v2/8.8.8.8?pretty"  # indented JSON
```

```bash
# country code only
curl -s {{.Base}}/v2/8.8.8.8 | jq -r .city.country.iso_code
```

## Routes

| Route | Answer |
|---|---|
| `GET /v2/{ip}` | MaxMind field names (`snake_case`), only fields with data, plus `asn` |
| `GET /v2/me` | the same for the caller's own address |
| `GET /{ip}`, `GET /?ip={ip}` | legacy format (`{"Data": {...}}`, `PascalCase`), compatible with klauspost/geoip-service |
| `GET /me` | legacy format for the caller, plus `"IP"` |
| `GET /readyz` | database build date and age; `503` when the data is too old |
| `GET /healthz`, `GET /version` | liveness, version |

Answer of `GET /v2/{ip}` (shortened):

```json
{
  "ip": "8.8.8.8",
  "city": {
    "continent": { "code": "NA", "names": { "en": "North America" } },
    "country": { "iso_code": "US", "names": { "en": "United States" } },
    "location": { "latitude": 37.751, "longitude": -97.822, "time_zone": "America/Chicago" }
  },
  "asn": { "number": 15169, "organization": "Google LLC", "network": "8.8.8.0/24" }
}
```

Useful fields: `city.country.iso_code`, `city.subdivisions[0].iso_code` (region, e.g. `CT`), `city.city.names.en`,
`city.location.time_zone`, `asn.organization`. An address with no data (private, reserved) answers `{"ip": "…"}`
only. A bad address gives `400`.

## Notes for scripts and AI agents

- Answers about an IP can be cached for an hour (`Cache-Control: public, max-age=3600`); `/me` is never cached.
- Browsers can call the API only from allowed origins (CORS allowlist); servers and scripts can call it freely.
- Please be gentle: no bulk scans. For many lookups, download the GeoLite2 database and use it locally.
- This page as Markdown: `curl {{.Base}}/` or `Accept: text/markdown`; as HTML: `{{.Base}}/?format=html`.

## About

Open source (MIT): <https://github.com/oriolrius/geoip>, version `{{.Version}}`.
This product includes GeoLite2 data created by MaxMind, available from <https://www.maxmind.com>.

---

Made by **Oriol Rius** — <https://oriolrius.cat>
