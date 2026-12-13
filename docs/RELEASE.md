# Release Guide

## Versioning

Use semantic version tags:

```sh
git tag -a v0.1.0 -m "v0.1.0"
git push origin v0.1.0
```

Pushing a `v*` tag triggers `.github/workflows/release.yml`.

## What Release Automation Does

1. Runs `go test ./...`.
2. Builds `orb` for:
   - Linux `amd64`, `arm64`
   - macOS `amd64`, `arm64`
   - Windows `amd64`
3. Packages archives:
   - `orb-linux-amd64.tar.gz`
   - `orb-linux-arm64.tar.gz`
   - `orb-darwin-amd64.tar.gz`
   - `orb-darwin-arm64.tar.gz`
   - `orb-windows-amd64.zip`
4. Verifies all five archives against their build checksums and generates a sorted `checksums.txt`.
5. Signs archives and checksums with Sigstore cosign through GitHub OIDC.
6. Publishes a GitHub Release.
7. For stable `vX.Y.Z` tags, downloads the published manifest with `gh`, verifies its digest against the publish job, and updates `Formula/orb.rb` in `vicentereig/homebrew-tap`. An unchanged formula skips the commit.

## Homebrew

After release:

```sh
brew install vicentereig/tap/orb
```

### Release credentials

GitHub Actions supplies the token for the Orb release. Only the publish job has repository write and OIDC permissions. The final tap step uses the separate Actions secret `HOMEBREW_TAP_TOKEN` from `vicentereig/orb`. It reads the existing formula and commits through [GitHub’s Contents API](https://docs.github.com/en/rest/repos/contents#create-or-update-file-contents), passing the file SHA to detect concurrent changes.

To rotate the secret, use a fine-grained token scoped to `vicentereig/homebrew-tap` with Contents read and write access. The account must be able to update the default branch. Run `gh secret set HOMEBREW_TAP_TOKEN --repo vicentereig/orb` and enter the token at the hidden prompt. Keep token values out of command arguments and workflow files.

If the tap step fails after publication, check the token expiry, repository grant and branch rules. Rerun the failed job after correcting access. The local check `ruby .github/tests/release.rb` uses synthetic archives and a simulated GitHub CLI. It never writes to GitHub.

## Go Install

```sh
go install github.com/vicentereig/orb/cmd/orb@v0.1.0
```
