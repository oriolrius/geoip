## v1.0.1 (2026-11-28)

First release with binaries (the v1.0.0 binaries job failed on Windows; its images are fine). See v1.0.0 below for
the features.

### Fix

- build on Windows (inode check only on Unix)

## v1.0.0 (2026-11-28)

First release: a from-scratch, drop-in replacement for the archived
[klauspost/geoip-service](https://github.com/klauspost/geoip-service).

- **Legacy API, unchanged**: `/{ip}`, `/?ip=` and the new `/me` give the same JSON as klauspost/geoip-service
  (checked on a real deployment: 290 client addresses, 0 differences).
- **v2 API**: `/v2/{ip}` and `/v2/me` with MaxMind field names and the ASN (optional `GeoLite2-ASN`).
- **Hot reload**: the databases are re-read when the file changes, swapped atomically, held in memory.
- **Operations**: `/healthz`, `/readyz` (fails when the data is older than `GEOIP_MAX_DB_AGE`), Prometheus
  `/metrics`, `/version`, `-healthcheck` for container health checks, JSON logs, graceful shutdown.
- **Security**: client address only from trusted proxies, CORS allowlist, method filter, timeouts; 12 MB distroless
  non-root image with SBOM and build provenance; multi-arch (amd64, arm64) and binaries for Linux, macOS, Windows.

### Feat

- GeoIP JSON API with hot-reloaded MaxMind databases
