# Contributing

Issues and pull requests are welcome: <https://github.com/oriolrius/geoip/issues>. Security problems: see
[SECURITY.md](SECURITY.md) (private reporting, not issues).

## Requirements for a change

1. **Tests.** New behaviour comes with automated tests, and a bug fix comes with a test that fails without the fix.
   Run `make test` (race detector). Coverage stays high (core packages > 90 %).
2. **Lint and security checks:** `make lint vuln` (golangci-lint with gosec, govulncheck). CI also runs CodeQL,
   gitleaks, fuzzing, OpenSSF Scorecard and a container smoke test; all must pass.
3. **Coding style:** `gofumpt` + `goimports` (`make fmt`), standard Go naming, no new dependency without a reason.
4. **Compatibility:** the legacy routes (`/{ip}`, `/?ip=`, `/me`) keep their JSON shape; `TestLegacySchemaCompatible`
   guards it.
5. **Commits:** [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`,
   `build(deps):` …), checked by commitizen in CI. The changelog and the version come from them.
6. **No secrets, no GeoIP data** in the repository (`*.mmdb` is ignored; tests build their own databases).

Optional local hooks (gitleaks, commitizen, lint, tests): `pre-commit install --hook-type pre-commit --hook-type commit-msg`.

## Releasing (maintainer)

```bash
cz bump                 # new version from the commits, updates CHANGELOG.md, tags vX.Y.Z
git push --follow-tags  # the Release workflow builds images and binaries, signs them and publishes the notes
```
