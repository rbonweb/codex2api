---
name: 'Manual release while GitHub Actions is blocked'
description: 'GitHub blocks Actions on rbonweb/codex2api (dispatch 422 since ~2026-11-05); release by hand mirroring fork-release, docker-image and release workflows'
metadata:
  type: reference
  modified: 2026-12-01
---

GitHub Actions on rbonweb/codex2api fails with 'Actions has been disabled for this repository' (HTTP 422 on dispatch), even though the repo's Actions permission reads enabled. Other rbonweb repos still run workflows. Last run here: 2026-11-05. v3.1.14 (2026-12-01) was released by hand.

Manual release recipe:
- Version: next patch after the higher of the newest fork vX.Y.Z tag on origin and the newest CHANGELOG.md version.
- Push an annotated tag 'codex2api vX.Y.Z' at the main merge commit.
- buildx per platform (linux/amd64 under QEMU on an arm64 Mac is fine) with BUILD_VERSION=vX.Y.Z, push by digest, then imagetools create the tags X.Y.Z, X.Y, vX.Y.Z and latest on ghcr.io/rbonweb/codex2api. gh needs the write:packages scope.
- Build binaries in golang (go.mod's version) plus node:22 for the frontend, with -buildvcs=false inside containers. Each archive holds the binary, README.md and .env.example, plus SHA256SUMS.txt. Publish with gh release create --verify-tag --generate-notes.
- Verify: /health returns build_version.

The app is not deployed on Render (owner, 2026-12-01), so skip the Render deploy hook. Related: [[project-owner-decisions-logs-replay]].
