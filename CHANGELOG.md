## v1.2.2 (2026-11-28)

Release metadata, no change in behaviour.

- Every release now ships an **SPDX SBOM** (`geoip_<version>.spdx.json`) and an **OpenVEX** document
  (`geoip_<version>.openvex.json`, from govulncheck), both checksummed and signed with Sigstore like the binaries.
- Dependency review blocks dependency licences outside the allowlist.
- Docs: how to verify a release and its signer, support scope and end of security updates, SCA and secrets policies,
  access-granting policy, attack surface (OpenSSF Baseline level 3 criteria, all but the second-reviewer one).

## v1.2.1 (2026-11-28)

Supply-chain and project hardening, no change in behaviour. OpenSSF Best Practices **passing** and **Baseline
levels 1–2** (project 17218).

- **Signed binaries:** every release archive has a Sigstore build-provenance bundle (`geoip_<version>.sigstore.json`,
  `gh attestation verify <file> --repo oriolrius/geoip`) next to `SHA256SUMS`.
- Base images pinned by digest; fuzz tests for the HTTP handler and the client address resolver (in CI).
- CI: OpenSSF Scorecard, gitleaks over the full history, commitizen and DCO checks on pull requests, dependency
  review; GitGuardian monitoring; secret scanning with push protection; `main` protected (pull requests + checks).
- Docs: design, threat model, governance, build from source, dependency policy, pre-commit hooks.

## v1.2.0 (2026-11-28)

`GET /` is now a usage page: HTML in a browser, Markdown for `curl`, scripts and AI agents (also at `/llms.txt`).
It has copy-paste examples, the database build date, the caller's own address and the author footer.

- Format: Markdown unless the client prefers HTML (`text/markdown` explicit and ranked at least as high as
  `text/html` → Markdown); `?format=md|html` forces one.
- New `GEOIP_PUBLIC_URL` (`-public-url`) for the base URL in the examples; otherwise it comes from the request
  (`X-Forwarded-Proto` believed only from trusted proxies, unsafe `Host` values are not printed).
- `robots.txt` allows `/` and `/llms.txt`; lookups stay disallowed.
- Behaviour change: `GET /` without `?ip=` answered `400` JSON; now it is the page. `/?ip=…` is unchanged.

### Feat

- usage page at / (HTML for browsers, Markdown for curl and AI agents, /llms.txt)

## v1.1.0 (2026-11-28)

`/metrics` gets its own listener, so it is never published by the reverse proxy in front of the API.

- New `-metrics-listen` / `GEOIP_METRICS_LISTEN`: when set, `/metrics` is served only there and the API port no
  longer answers it. **The container image sets `:9100` and exposes it**: if you scraped `:8080/metrics` from the
  image, scrape `:9100/metrics` now. The binary keeps the old behaviour unless you set the option.
- Ready for Docker label discovery: `prometheus.io/scrape: "true"` + `prometheus.io/port: "9100"` (example in
  `deploy/compose.yaml`); README section *Observability* (logs, metrics, alert ideas).

### Feat

- separate metrics listener (GEOIP_METRICS_LISTEN, :9100 in the image)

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
