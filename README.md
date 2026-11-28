# geoip

[![CI](https://github.com/oriolrius/geoip/actions/workflows/ci.yml/badge.svg)](https://github.com/oriolrius/geoip/actions/workflows/ci.yml)
[![CodeQL](https://github.com/oriolrius/geoip/actions/workflows/codeql.yml/badge.svg)](https://github.com/oriolrius/geoip/actions/workflows/codeql.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/oriolrius/geoip.svg)](https://pkg.go.dev/github.com/oriolrius/geoip)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
[![OpenSSF Best Practices](https://www.bestpractices.dev/projects/17218/badge)](https://www.bestpractices.dev/projects/17218)
[![OpenSSF Baseline](https://www.bestpractices.dev/projects/17218/baseline)](https://www.bestpractices.dev/projects/17218)
[![OpenSSF Scorecard](https://api.scorecard.dev/projects/github.com/oriolrius/geoip/badge)](https://scorecard.dev/viewer/?uri=github.com/oriolrius/geoip)

A small, fast HTTP API that tells you where an IP address is: country, region, city, time zone and (optionally)
network owner (ASN). It reads MaxMind-format databases (GeoLite2, GeoIP2, or DB-IP Lite) and **reloads them by itself
when they change on disk**: no restart, no stale data.

```console
$ curl -s https://geoip.example.com/v2/8.8.8.8 | jq '{ip, country: .city.country.iso_code, asn: .asn.organization}'
{ "ip": "8.8.8.8", "country": "US", "asn": "GOOGLE" }
```

It is a from-scratch replacement for [klauspost/geoip-service](https://github.com/klauspost/geoip-service)
(archived in 2016) and answers its routes with **the same JSON fields and values**, so existing clients keep working.

## Why

A GeoIP service tends to rot silently: the database ages, the image under it stops getting security fixes, and
nothing tells you. This project is built so that this does not happen:

- **Never stale.** The databases are re-read when the file changes (checked every minute). The swap is atomic and
  safe under load: databases live in memory, so a reload never frees data a request is still reading.
- **Says when it is old.** `/readyz` fails and `/metrics` exposes the build date when the data is older than
  `GEOIP_MAX_DB_AGE` (default 10 days). Point your monitoring at it.
- **Not tied to one vendor.** Any MaxMind-format City database works: MaxMind GeoLite2/GeoIP2 or
  [DB-IP IP to City Lite](https://db-ip.com/db/lite.php) (CC BY 4.0).
- **Small and locked down.** Static Go binary, 12 MB distroless image, non-root, read-only file system, no shell.
- **Maintained by machines too.** CI runs tests with the race detector, golangci-lint, govulncheck (also weekly),
  CodeQL and a container smoke test; Dependabot keeps Go modules, Actions and the base image current.

## API

All answers are JSON (`application/json; charset=utf-8`). Add `?pretty` to indent them.

| Route | Answer |
|---|---|
| `GET /` | Usage page: **HTML** for browsers, **Markdown** for `curl`, scripts and AI agents (also `/llms.txt`; `?format=md\|html` forces one) |
| `GET /v2/{ip}` | Current format: MaxMind field names (`snake_case`), only fields with data, plus `asn` when an ASN database is loaded |
| `GET /v2/me` | The same for the caller's own address (see *Client address*) |
| `GET /{ip}`, `GET /?ip={ip}` | Legacy format, identical to klauspost/geoip-service: `{"Data": {...}, "Error": ""}` with `PascalCase` fields |
| `GET /me` | Legacy format for the caller's own address, plus `"IP"` |
| `GET /healthz` | Liveness: `200` while the process serves |
| `GET /readyz` | Readiness: `200` when the City database is loaded and not older than `GEOIP_MAX_DB_AGE`, else `503`; shows the build date of each database |
| `GET /metrics` | Prometheus metrics; on its own port when `GEOIP_METRICS_LISTEN` is set (the image does: `:9100`) |
| `GET /version` | Build version |

Answers about an IP have `Cache-Control: public, max-age=3600` and `Last-Modified` = database build time. Answers
for `/me` are `private, no-store`. A bad address gives `400`; no database loaded gives `503`.

<details>
<summary>Example: <code>GET /v2/81.0.1.1</code> (shortened)</summary>

```json
{
  "ip": "81.0.1.1",
  "city": {
    "city": { "names": { "en": "Barcelona" }, "geoname_id": 3128760 },
    "continent": { "names": { "en": "Europe" }, "code": "EU", "geoname_id": 6255148 },
    "country": { "names": { "en": "Spain" }, "iso_code": "ES", "geoname_id": 2510769 },
    "subdivisions": [{ "names": { "en": "Catalonia" }, "iso_code": "CT", "geoname_id": 3336901 }],
    "location": { "latitude": 41.3888, "longitude": 2.159, "time_zone": "Europe/Madrid", "accuracy_radius": 20 }
  }
}
```
</details>

### Usage page (`/`)

`GET /` explains the API with copy-paste examples, the database build date and the caller's own address. Markdown
is sent unless the client asks for HTML: browsers get a light/dark HTML page, `curl` and AI agents (which send
`Accept: text/markdown` or no HTML at all) get Markdown. Markdown wins when `text/markdown` is listed explicitly and
ranks at least as high as `text/html`. `/?ip={ip}` still does the legacy lookup.

### Client address (`/me`)

By default the client is the TCP peer. Behind a reverse proxy, list the proxy in `GEOIP_TRUSTED_PROXIES`: only then
are `X-Forwarded-For` (read from the right, skipping trusted hops, so a client cannot forge it) and `X-Real-IP`
believed.

## Configuration

Flags or environment variables:

| Flag | Environment | Default | Meaning |
|---|---|---|---|
| `-listen` | `GEOIP_LISTEN` | `:8080` | Listen address |
| `-metrics-listen` | `GEOIP_METRICS_LISTEN` | — (image: `:9100`) | Serve `/metrics` only on this address, off the public port. Empty = on `-listen` |
| `-public-url` | `GEOIP_PUBLIC_URL` | — | Base URL shown on the usage page (e.g. `https://geoip.example.com`); empty = from the request |
| `-city-db` | `GEOIP_CITY_DB` | `/data/GeoLite2-City.mmdb` | City database (required to answer) |
| `-asn-db` | `GEOIP_ASN_DB` | — | ASN database (optional) |
| `-reload-interval` | `GEOIP_RELOAD_INTERVAL` | `1m` | How often to check the files for changes |
| `-max-db-age` | `GEOIP_MAX_DB_AGE` | `240h` | `/readyz` fails when the City data is older (`0` = off) |
| `-cache-max-age` | `GEOIP_CACHE_MAX_AGE` | `1h` | `Cache-Control` max-age of answers about an IP |
| `-cors-origins` | `GEOIP_CORS_ORIGINS` | — | Comma-separated browser origins allowed, or `*` |
| `-trusted-proxies` | `GEOIP_TRUSTED_PROXIES` | — | Comma-separated proxy addresses or networks |
| `-pretty` | `GEOIP_PRETTY` | `false` | Indent JSON by default |
| `-log-format` | `GEOIP_LOG_FORMAT` | `json` | `json` or `text` (to stderr) |
| `-log-level` | `GEOIP_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` |
| `-healthcheck` | — | — | Ask the local `/healthz` and exit `0`/`1` (container health check) |
| `-version` | — | — | Print the version |

A missing database at start is not fatal: the service starts, answers `503`, and loads the file as soon as it appears
(for example after the first run of `geoipupdate`).

## Observability

- **Logs:** JSON lines on stderr (`time`, `level`, `msg`, fields), so a Docker log collector (Grafana Alloy
  `loki.source.docker`, Promtail, Vector…) picks them up as they are. Query example in Loki:
  `{container_name="geoip"} | json | level="ERROR"`.
- **Metrics:** Prometheus text on `/metrics`. In the image they listen on **`:9100`**, a port you do not publish
  through the reverse proxy, so the public API never shows them. Main series: `geoip_http_requests_total`,
  `geoip_http_request_duration_seconds`, `geoip_database_build_timestamp_seconds{kind}`,
  `geoip_database_loads_total`, `geoip_database_load_errors_total`, plus Go and process metrics.
- **Alert idea:** `time() - geoip_database_build_timestamp_seconds{kind="City"} > 10*86400` (data not updated), or
  `increase(geoip_database_load_errors_total[1h]) > 0`.
- **Docker label discovery** (Prometheus/Alloy `prometheus.io/*` convention): label the container
  `prometheus.io/scrape: "true"` and `prometheus.io/port: "9100"`. The port is `EXPOSE`d in the image, so
  discovery that matches the label against the container's ports finds it.

## Run it

**Container** (images for `linux/amd64` and `linux/arm64`, with SBOM and signed build provenance):

```bash
docker run -d --name geoip --read-only --cap-drop ALL -p 127.0.0.1:8080:8080 \
  -v /srv/geoip:/data:ro ghcr.io/oriolrius/geoip:1
```

The directory must be readable by the image user (uid `65532`). Mount the **directory**, not a single file: tools
such as `geoipupdate` replace the file with a new one, and a single-file bind mount would keep showing the old one.

**With automatic updates:** [`deploy/compose.yaml`](deploy/compose.yaml) runs MaxMind's official
[`geoipupdate`](https://github.com/maxmind/geoipupdate) next to the service. You need a free
[MaxMind account](https://www.maxmind.com/en/geolite2/signup) and licence key.

**Binary:** download it from [Releases](https://github.com/oriolrius/geoip/releases) (check `SHA256SUMS`), or
`go install github.com/oriolrius/geoip/cmd/geoip@latest`.

## Verify a release

Every release is built by GitHub Actions from a tag, and signed with Sigstore (keyless). The expected signer is the
workflow **`https://github.com/oriolrius/geoip/.github/workflows/release.yml`** on a `refs/tags/v*` ref.

```bash
# binaries: checksum, then authenticity and signer identity
sha256sum -c SHA256SUMS --ignore-missing
gh attestation verify geoip_1.2.1_linux_amd64.tar.gz --repo oriolrius/geoip \
  --signer-workflow oriolrius/geoip/.github/workflows/release.yml

# container image (provenance + SBOM are attached to the image)
gh attestation verify oci://ghcr.io/oriolrius/geoip:1.2.1 --repo oriolrius/geoip
```

Each release also ships an SPDX SBOM (`geoip_<version>.spdx.json`) and an OpenVEX document
(`geoip_<version>.openvex.json`, from govulncheck: known vulnerabilities in dependencies and whether they affect geoip).

## Migrating from klauspost/geoip-service

1. Run this service next to the old one, with the same database.
2. Compare: the old routes give the same JSON. (Checked on a real deployment: 290 client addresses, IPv4 and IPv6,
   0 differences.) Two small changes: `Last-Modified` is the database build time (was the start time), and compact
   JSON unless `?pretty` or `GEOIP_PRETTY=true`.
3. Point the reverse proxy at the new service. `Traits.IsAnonymousProxy` and `IsSatelliteProvider` are always
   `false`: MaxMind removed those fields from GeoLite2.

## Build from source

Requirements: **Go 1.26** or newer (the exact toolchain is pinned in `go.mod`; Go downloads it when needed),
`make` (optional), Docker with BuildKit (only for the image). No C compiler: the build is static (`CGO_ENABLED=0`).

```bash
git clone https://github.com/oriolrius/geoip && cd geoip
make build                       # → bin/geoip   (or: CGO_ENABLED=0 go build -o bin/geoip ./cmd/geoip)
make docker                      # container image
```

### Dependencies

Go modules only, listed in [`go.mod`](go.mod) and pinned by checksum in [`go.sum`](go.sum) (`go mod verify` in CI).
Direct dependencies are chosen for being widely used and maintained: `oschwald/geoip2-golang` (MaxMind reader),
`prometheus/client_golang` (metrics), `maxmind/mmdbwriter` (tests only). Container base images and GitHub Actions
are pinned by digest / commit SHA. Dependabot proposes updates every week (Go modules, Actions, base images);
govulncheck, dependency review and CodeQL check them before merge.

## Development

```bash
make test      # go test -race
make lint      # golangci-lint
make vuln      # govulncheck
make docker    # build the image
make run CITY_DB=/path/to/GeoLite2-City.mmdb
```

Tests write their own tiny databases with [mmdbwriter](https://github.com/maxmind/mmdbwriter); the repository has no
GeoIP data. Commits follow [Conventional Commits](https://www.conventionalcommits.org/); releases are cut with
[Commitizen](https://commitizen-tools.github.io/commitizen/) (`cz bump`), see [CONTRIBUTING.md](CONTRIBUTING.md).

## Project

[Design](docs/DESIGN.md) · [Threat model](docs/THREAT_MODEL.md) · [Governance](GOVERNANCE.md) ·
[Contributing](CONTRIBUTING.md) · [Security policy](SECURITY.md) · [Changelog](CHANGELOG.md)

## Data and licences

The code is under the [MIT licence](LICENSE). The databases are **not** part of this project and have their own terms:
GeoLite2 is © MaxMind, under the [GeoLite2 EULA](https://www.maxmind.com/en/geolite2/eula) (attribution required:
*"This product includes GeoLite2 data created by MaxMind, available from https://www.maxmind.com"*; keep it updated,
which this service makes easy); DB-IP Lite is under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/).

## Author

Made by [Oriol Rius](https://oriolrius.cat) for his own infrastructure and shared as is. It is a personal project with
no commercial interest. Notes and write-ups: [oriolrius.blog](https://oriolrius.blog). Professional work:
[oriolrius.me](https://oriolrius.me).
