---
name: 'Releases run on GitHub Actions again (manual recipe kept as fallback)'
description: 'Owner re-enabled Actions on rbonweb/codex2api 2026-12-04; push to main or dispatch fork-release.yml releases; manual recipe only if Actions is blocked again'
metadata:
  type: reference
  modified: 2026-12-04
---

GitHub Actions was blocked on rbonweb/codex2api from about 2026-11-05 until the owner re-enabled it on 2026-12-04. v3.1.14 and v3.1.15 were released by hand. v3.1.16 was released by the workflows again: dispatch fork-release.yml, which tags the version and starts Build Docker Image and Release.

Normal path: a push to main, or `gh workflow run fork-release.yml -R rbonweb/codex2api --ref main`. Pushes are ignored when they only touch docs/** or **/*.md.

Fallback, only if Actions is blocked again:
- Version: next patch after the higher of the newest fork tag and the newest CHANGELOG.md version.
- Push an annotated tag 'codex2api vX.Y.Z'.
- buildx per platform with BUILD_VERSION=vX.Y.Z, then imagetools create the tags X.Y.Z, X.Y, vX.Y.Z and latest on ghcr.io/rbonweb/codex2api. gh needs the write:packages scope.
- Build binaries in golang plus node:22 containers with -buildvcs=false, then gh release create --verify-tag --generate-notes.
- Verify that /health returns build_version.
- Build on a remote build server, not the owner's Mac.
