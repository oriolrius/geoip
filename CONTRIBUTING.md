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
6. **Sign-off (DCO):** every commit carries `Signed-off-by: Name <email>` (`git commit -s`), stating that you have the
   right to submit it under the project licence ([Developer Certificate of Origin](https://developercertificate.org/)).
   CI rejects pull requests with unsigned-off commits.
7. **Dependencies:** only licences from the allowlist in [SECURITY.md](SECURITY.md#dependency-sca-policy); the
   dependency review blocks anything else, and known vulnerabilities of moderate severity or higher.
8. **No secrets, no GeoIP data** in the repository (`*.mmdb` is ignored; tests build their own databases).

Optional local hooks (gitleaks, commitizen, lint, tests): `pre-commit install --hook-type pre-commit --hook-type commit-msg`.

`main` is protected: every change, also the maintainer's, lands through a pull request with green checks.

## Releasing (maintainer)

```bash
git switch -c release/next && cz bump    # version from the commits, CHANGELOG.md, local tag vX.Y.Z
git push -u origin HEAD && gh pr create --fill && gh pr merge --merge   # merge commit keeps the tagged commit
git push origin vX.Y.Z                    # the Release workflow builds, signs and publishes with the notes
```
