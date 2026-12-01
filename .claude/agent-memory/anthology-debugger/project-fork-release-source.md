---
name: 'Fork release source and disabled issues'
description: 'Update checker, image and links point at rbonweb/codex2api; fork has GitHub issues and discussions disabled'
metadata:
  type: project
  modified: 2026-12-01
---

systemUpdateRepo in admin/system_update.go is rbonweb/codex2api; the fork release workflow (.github/workflows/release.yml) names assets codex2api_<ver>_<os>_<arch>.tar.gz/.zip plus SHA256SUMS.txt and stamps the version as vX.Y.Z via ldflags. The browser caches the latest release under localStorage key codex2api_latest_release_fork (the old key codex2api_latest_release held upstream data and is purged). The fork has GitHub issues and discussions disabled, so issue-template and CONTRIBUTING links stay on upstream; DefaultModelPricingSyncURL stays on upstream pricing.json. Why: owner saw upstream versions in the admin UI. How to apply: when syncing from upstream, re-check that merges do not reintroduce james-6-23 in the update checker, compose images or UI links.
