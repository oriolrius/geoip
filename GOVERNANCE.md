# Governance

`geoip` is a personal open source project with one maintainer, run as a benevolent dictatorship: the maintainer
decides, and discusses decisions in public GitHub issues and pull requests.

## Members and access to sensitive resources

| Member | Role | Access |
|---|---|---|
| Oriol Rius ([@oriolrius](https://github.com/oriolrius)) | Maintainer, owner | GitHub repository (admin), GitHub Actions secrets, GitHub Packages (`ghcr.io/oriolrius/geoip`), private vulnerability reports, OpenSSF Best Practices entry |

There are no other members with write or secret access. The account uses two-factor authentication.

## Roles and responsibilities

- **Maintainer:** reviews and merges pull requests, keeps CI and dependencies green, handles vulnerability reports
  (see [SECURITY.md](SECURITY.md)), cuts releases, updates the documentation and the threat model.
- **Contributors:** anybody; they follow [CONTRIBUTING.md](CONTRIBUTING.md) (tests, checks, DCO sign-off).
- **Users:** report bugs and ideas in GitHub issues.

## Granting access

Escalated permissions (write, admin, release, secrets, package publishing) are given only after a review of the
person: a history of good, reviewed contributions to this project, a known identity, two-factor authentication on
their account, and agreement with this document and [SECURITY.md](SECURITY.md). Access is the minimum needed for the
role and is removed when no longer used. New maintainers are added by the current maintainer after sustained, good contributions; this file is updated in the
same pull request.
