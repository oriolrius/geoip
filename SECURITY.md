# Security policy

## Supported versions

| Version | Supported |
|---|---|
| Latest minor release (e.g. 1.2.x today) | Yes: bug and security fixes, as patch releases |
| Older minor releases | No: they stop getting security updates the day a new minor release is published |
| Major version 0 / pre-releases | None exist |

Support lasts as long as the project is maintained; the end of maintenance will be announced in this file and in
the README at least 3 months before. Upgrade inside the major version (`ghcr.io/oriolrius/geoip:1`) to stay
supported; the API keeps backward compatibility within a major version.

## Reporting a vulnerability

Please do **not** open a public issue. Use GitHub's private
[vulnerability reporting](https://github.com/oriolrius/geoip/security/advisories/new) for this repository.
You get an answer within a week. Once a fix is released, the advisory is published with credit to you (unless you
prefer otherwise).

## Published vulnerabilities

Fixed vulnerabilities are published as [GitHub Security Advisories](https://github.com/oriolrius/geoip/security/advisories)
(with CVE when applicable) and in the release notes. **None so far.** The threat model is in
[docs/THREAT_MODEL.md](docs/THREAT_MODEL.md).

## Dependency (SCA) policy

- **Threshold:** a known vulnerability of severity *moderate* or higher in a dependency, any malware advisory, or a
  dependency licence outside the allowlist (MIT, Apache-2.0, BSD-2/3-Clause, ISC, MPL-2.0, Unlicense, 0BSD) blocks
  the change. Vulnerabilities that are reachable from geoip's code are fixed within 14 days (critical: 7 days);
  unreachable ones are fixed at the next dependency update and declared in the release's OpenVEX document.
- **Automatic evaluation:** every pull request runs dependency review (vulnerabilities, malware, licences) and
  govulncheck; Dependabot opens updates weekly; govulncheck also runs weekly on `main`.
- **Before a release:** the Release workflow runs the tests and govulncheck first and stops on any finding; the
  OpenVEX document records the vulnerability status of the released code.

## Secrets and credentials policy

- The project needs no long-lived secrets: CI uses the short-lived, least-privilege `GITHUB_TOKEN` and keyless
  Sigstore signing (OIDC). No personal tokens are stored as repository secrets.
- Secrets never go into the repository: gitleaks scans the full history in CI and as a pre-commit hook; GitHub secret
  scanning with push protection and GitGuardian monitor every push.
- Access to the GitHub account and its settings needs two-factor authentication. If a credential is ever exposed it is
  revoked at once, rotated, and the event is published as an advisory when users are affected.

## What the project does to stay safe

- Static binary on a distroless base image, non-root user, no shell; runs with a read-only file system.
- CI: race-detector tests, fuzzing, golangci-lint (incl. gosec), govulncheck on every push and weekly, CodeQL,
  gitleaks (full history), OpenSSF Scorecard, dependency review on pull requests.
- Dependabot for Go modules, GitHub Actions (pinned by commit SHA) and the base image.
- Release images carry an SBOM and signed build provenance; release binaries have `SHA256SUMS` and a Sigstore
  bundle (`gh attestation verify <file> --repo oriolrius/geoip`).
