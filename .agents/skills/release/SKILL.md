---
name: release
description: Use when preparing, tagging or publishing a boxray release. Covers pre-release checks, version choice and the tag.
---

# Release

Tagging publishes binaries. Get the maintainer's explicit go-ahead for the version number before pushing a tag.

## 1. Check

```bash
git switch main && git pull --ff-only
git status --short          # must be empty
go test -race ./...
golangci-lint run
```

CI must be green on this commit, including the end-to-end job.

Scan one real machine locally and with `--host`, and compare the results.

## 2. Choose the version

Semantic Versioning, from the Conventional Commits since the last tag:

- **Patch:** fixes only
- **Minor:** new collectors, flags or optional output
- **Major:** a changed or removed flag, or a major `schema_version`

Before 1.0.0, breaking changes bump the minor version.

`schema_version` has its own numbering. Check that it was bumped if the output changed since the last tag.

## 3. Write the changelog

Update `CHANGELOG.md` for users: what they can now do, what changed, what to do about breaking changes. Leave out refactors. Commit as `chore(release): vX.Y.Z`.

## 4. Tag

```bash
git tag -a vX.Y.Z -m "vX.Y.Z"
git push origin vX.Y.Z
```

CI builds static binaries for Linux and macOS, on amd64 and arm64, with checksums.

## 5. Verify

Download a published binary, check its checksum, and run `boxray version` and a scan.

Never move or reuse a published tag: the Go module proxy keeps the first version it saw. Fix a bad release with a new patch.
