# Contributing

Issues and pull requests are welcome.

1. Keep changes small and tested: `make test lint vuln` must pass.
2. The legacy routes (`/{ip}`, `/?ip=`, `/me`) must keep their JSON shape; `TestLegacySchemaCompatible` guards it.
3. Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat:`, `fix:`, `docs:`, `build(deps):` …).
   The changelog and the version come from them.

## Releasing (maintainer)

```bash
cz bump                 # new version from the commits, updates CHANGELOG.md, tags vX.Y.Z
git push --follow-tags  # the Release workflow builds the images and binaries and publishes the notes
```
