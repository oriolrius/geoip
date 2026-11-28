# Design

`geoip` is one static Go binary. It answers HTTP requests about IP addresses from MaxMind-format databases that
another process (usually MaxMind's `geoipupdate`) keeps up to date on disk.

## Actors and actions

```mermaid
flowchart LR
  client["Client<br/>(browser, script, server, AI agent)"]
  proxy["Reverse proxy<br/>(TLS, optional)"]
  subgraph geoip["geoip process"]
    api["API listener :8080<br/>/, /{ip}, /me, /v2/*, /readyz"]
    metrics["Metrics listener :9100<br/>/metrics"]
    store["Database store<br/>(in memory, atomic swap)"]
    watcher["Watcher<br/>(stat every minute)"]
  end
  files[("Data directory<br/>GeoLite2-City.mmdb<br/>GeoLite2-ASN.mmdb")]
  updater["geoipupdate<br/>(MaxMind)"]
  maxmind["MaxMind download service"]
  prom["Prometheus / Alloy"]
  logs["Log collector<br/>(stderr, JSON)"]

  client -->|HTTPS| proxy -->|HTTP| api
  api -->|lookup| store
  watcher -->|stat, read, validate| files
  watcher -->|swap| store
  updater -->|download| maxmind
  updater -->|write + rename| files
  prom -->|scrape| metrics
  geoip -.->|logs| logs
```

| Actor | Actions | Trust |
|---|---|---|
| Client | `GET` lookups, the usage page; nothing else (other methods → `405`) | untrusted |
| Reverse proxy | terminates TLS, forwards requests, sets `X-Forwarded-For` / `X-Real-IP` / `X-Forwarded-Proto` | trusted **only** when its address is in `GEOIP_TRUSTED_PROXIES` |
| Watcher (in process) | `stat` the database files; on change, read, open and validate (`database_type`), then swap | internal |
| `geoipupdate` | writes new database files atomically (temp file + rename) | trusted by the operator; outside this project |
| Prometheus / Alloy | reads `/metrics` on the separate listener | internal network only |
| Operator | sets the configuration (flags or `GEOIP_*`), mounts the data read-only | trusted |

## Request flow

1. `wrap` (middleware): security headers, CORS for allowed origins, method filter, metrics.
2. Router: `/` → usage page (HTML or Markdown by `Accept`); `/{ip}`, `/?ip=` → legacy JSON; `/v2/{ip}` → v2 JSON;
   `/me`, `/v2/me` → client address from `clientip` (forwarding headers only from trusted proxies).
3. Lookup in the current snapshot of the City (and ASN) database; JSON answer with cache headers.

## Data and state

- No database of its own, no writes, no outbound network connections. The only input files are the `.mmdb`
  databases, opened read-only and held in memory, so a reload never frees memory a lookup still uses.
- A database that fails to open or has the wrong type is rejected; the previous one keeps serving.
- No secrets, no user data stored. Logs contain request errors and database events, not client addresses.

See [THREAT_MODEL.md](THREAT_MODEL.md) for the security assessment.
