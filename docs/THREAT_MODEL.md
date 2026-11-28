# Security assessment (threat model)

Scope: the `geoip` service as released (binary and container image), deployed behind a reverse proxy as documented.
Method: STRIDE on the actors and data flows of [DESIGN.md](DESIGN.md). Reviewed for every minor release.

## Assets

1. **Availability** of the lookup API (other sites depend on it, e.g. for language routing).
2. **Integrity** of the answers (a wrong country can send a visitor to the wrong page).
3. The host the service runs on.

## Attack surface

| Entry point | Who reaches it | Critical code path | Notes |
|---|---|---|---|
| HTTP API `:8080` (`/`, `/{ip}`, `/me`, `/v2/*`, `/readyz`…) | anybody, through the reverse proxy | `api.wrap` → router → `parseIP` / `clientip.ClientIP` → in-memory lookup → JSON or template rendering | the only network input; GET/HEAD/OPTIONS only; fuzzed (`FuzzHandler`) |
| Forwarding headers (`X-Forwarded-For`, `X-Real-IP`, `X-Forwarded-Proto`) and `Host` | client or proxy | `clientip`, `baseURL` | believed only from trusted proxies; `Host` validated; fuzzed (`FuzzClientIP`) |
| Metrics `:9100` | internal network | Prometheus handler | not published by the proxy |
| Database files | `geoipupdate`, operator | `geodb.Load` (read, open, validate, swap) | read-only mount; parser is the MaxMind reader library |
| Configuration (flags, `GEOIP_*`) | operator | `parseConfig` | trusted input |
| Build and release pipeline | maintainer (tags), Dependabot (PRs) | GitHub Actions | see T8 |

## Threats and controls

| # | Threat (STRIDE) | Likely impact | Controls |
|---|---|---|---|
| T1 | **Spoofing** the client address for `/me` with forged `X-Forwarded-For` / `X-Real-IP` | wrong answer for that caller | headers believed only from `GEOIP_TRUSTED_PROXIES`; `X-Forwarded-For` read from the right, skipping trusted hops; fuzz-tested property: an untrusted peer always gets its own address |
| T2 | **Tampering** with the database files | wrong answers for everybody | files mounted read-only; written only by `geoipupdate` (HTTPS from MaxMind); every load validates the format and `database_type`; a broken file never replaces a good one |
| T3 | **Stale data** (updater broken) | answers slowly drift | `/readyz` fails and `geoip_database_build_timestamp_seconds` shows the age (`GEOIP_MAX_DB_AGE`), for alerts |
| T4 | **Information disclosure**: `/metrics` or internals exposed publicly | reconnaissance | metrics on a separate listener (`:9100`) not published by the proxy; no stack traces in answers; `X-Content-Type-Options`, `Referrer-Policy`, strict CSP on the HTML page |
| T5 | **Cross-site use / XSS / cache poisoning** | content injection, data leak between users | CORS allowlist; HTML templates auto-escape; `Host` header validated before it is printed; per-client pages (`/`, `/me`) are `private, no-store`; `Vary: Origin, Accept` |
| T6 | **Denial of service** (floods, slow clients, big headers) | API unavailable | read/write/idle timeouts, 16 KiB header limit, GET/HEAD only, lookups are in-memory microseconds; rate limiting is left to the reverse proxy (documented) |
| T7 | **Elevation of privilege** through the container or a dependency | host compromise | distroless static image, non-root user, read-only root file system, `cap_drop ALL` in the example; no shell; govulncheck, CodeQL, gosec and Dependabot; base images pinned by digest |
| T8 | **Supply chain**: tampered release or CI | malicious binary | actions pinned by commit SHA, least-privilege tokens, protected `main` (PR + checks), gitleaks, signed provenance (Sigstore) for images and binaries, SBOM |
| T9 | **Repudiation** | unclear history | signed-off commits (DCO), Conventional Commits, public CI logs and releases |

## Residual risks

- A compromised MaxMind account or download path would deliver wrong data in a valid format (T2): accepted;
  `geoipupdate` uses HTTPS and MaxMind's own checks.
- The service has no built-in rate limit (T6): the reverse proxy must provide it when the API is public.
