# geoip — agent instructions

- Go service; entry point `cmd/geoip`, packages in `internal/` (`geodb` = reloadable databases, `api` = HTTP,
  `clientip` = client address behind proxies, `testdb` = test databases).
- Before every commit: `make test lint vuln` (race tests, golangci-lint v2 config in `.golangci.yml`, govulncheck).
- Never commit GeoIP databases (`*.mmdb`): tests build their own with `internal/testdb`.
- Legacy JSON shape is a public contract (see README *Migrating*); `TestLegacySchemaCompatible` must keep passing.
- Conventional commits; release = `cz bump` + `git push --follow-tags` (the workflow publishes the notes from
  CHANGELOG.md, so the section must exist).
- Go toolchain pinned in `go.mod` (`toolchain`); bump it when govulncheck reports standard-library issues.
