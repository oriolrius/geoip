# Security policy

## Supported versions

Only the latest release gets security fixes.

## Reporting a vulnerability

Please do **not** open a public issue. Use GitHub's private
[vulnerability reporting](https://github.com/oriolrius/geoip/security/advisories/new) for this repository.
You get an answer within a week. Once a fix is released, the advisory is published with credit to you (unless you
prefer otherwise).

## Published vulnerabilities

Fixed vulnerabilities are published as [GitHub Security Advisories](https://github.com/oriolrius/geoip/security/advisories)
(with CVE when applicable) and in the release notes. **None so far.** The threat model is in
[docs/THREAT_MODEL.md](docs/THREAT_MODEL.md).

## What the project does to stay safe

- Static binary on a distroless base image, non-root user, no shell; runs with a read-only file system.
- CI: race-detector tests, fuzzing, golangci-lint (incl. gosec), govulncheck on every push and weekly, CodeQL,
  gitleaks (full history), OpenSSF Scorecard, dependency review on pull requests.
- Dependabot for Go modules, GitHub Actions (pinned by commit SHA) and the base image.
- Release images carry an SBOM and signed build provenance; release binaries have `SHA256SUMS` and a Sigstore
  bundle (`gh attestation verify <file> --repo oriolrius/geoip`).
