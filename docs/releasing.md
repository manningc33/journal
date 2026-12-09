# Releasing

A release is built by the `Release` workflow (`.github/workflows/release.yml`).
It publishes the archives for Linux, macOS and Windows, `checksums.txt`, an SBOM per archive and a build attestation.

## Cutting a release

On GitHub, open Actions, pick `Release`, press "Run workflow" on `main` and choose `patch`, `minor` or `major`.
The workflow works out the next version from the latest `vX.Y.Z` tag, tags that commit and publishes the release.

The workflow refuses to run from a branch other than `main`, or when there are no commits since the last release.

## Cutting a prerelease

Push a tag yourself:

```bash
git tag v1.0.0-rc1 && git push origin v1.0.0-rc1
```

A tag with a suffix like `-rc1` is published as a prerelease, which `journal update` does not install.

## If a run fails

If the workflow fails after the tag was pushed, delete the tag, fix the problem and run it again:

```bash
git push --delete origin vX.Y.Z
```

If the failed run got as far as creating the release page, delete that too, with `gh release delete vX.Y.Z`.

## Trying it locally

| Command | What it does |
|---|---|
| `make release-check` | validates `.goreleaser.yaml` |
| `make snapshot` | builds the same archives into `dist/` without publishing anything |

CI runs both on every pull request.
