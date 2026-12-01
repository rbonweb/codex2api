---
name: 'Upstream port gotchas'
description: 'Where upstream codex2api commits stop applying cleanly to this Codex-only fork'
metadata:
  type: project
  modified: 2026-11-26
---

Porting upstream commits: usage_logs insert has 71 columns here (upstream 72, video_seconds). Upstream tests that fake a relay or api-key upstream (base_url) cannot run here; use the local TLS plus CONNECT proxy fixture for chatgpt.com in a child process (see admin/intelligence_check_quota_hold_test.go). Quiet-hours style time settings must be stored in UTC, with the editor converting to the browser zone. frontend/src/lib/intelligenceCheck.ts still has Chinese labels from before the fork.
**Why:** each of these cost rework during the 2026-11 sync of 115 upstream commits.
**How to apply:** check them first when cherry-picking with git apply --3way. UPSTREAM_SYNC.md holds the per-commit decisions.
