---
name: 'Upstream port gotchas'
description: 'Where upstream codex2api commits stop applying cleanly to this Codex-only fork'
metadata:
  type: project
  modified: 2026-12-04
---

Porting upstream commits: usage_logs insert has 75 columns here since the native-images port (upstream has 76 with video_seconds); the batch row cap is postgresMaxBindParams / usageLogInsertColumnCount and the fork keeps QueryExecModeExec on that insert. The settings upsert in database/postgres.go uses hand-numbered params with gaps ($127/$128 are used in SET); new settings are appended after the highest one ($131 plan allowlists, $132 auto sync mode, $133 native images). Upstream tests that fake a relay or api-key upstream (base_url) cannot run here; use the Resin Codex fixture (codexRestoredUseResin) or the local TLS plus CONNECT proxy fixture. Quiet-hours style time settings are stored in UTC. The fork keeps APIKeyMultiSelect inline in frontend/src/pages/Accounts.tsx (upstream has a component file), and its zh-TW.json is a partial locale: for heavy locale conflicts take the fork file with git checkout --ours and re-add only the Codex keys. Upstream UI tests that eval handlers from Accounts.tsx source (accountScheduler.test.mjs) need the fork-only variables supplied. npm in node:22 strips the libc fields from package-lock.json, so bump lock entries by hand instead of regenerating. frontend/src/lib/intelligenceCheck.ts still has Chinese labels from before the fork.
**Why:** each of these cost rework during the 2026-11 and 2026-12 syncs of 115 and 73 upstream commits.
**How to apply:** check them first when cherry-picking with git cherry-pick -n. UPSTREAM_SYNC.md holds the per-commit decisions.
