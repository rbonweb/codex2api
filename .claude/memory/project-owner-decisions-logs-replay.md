---
name: 'Owner declined prompt replay and usage logs'
description: 'Owner 2026-12-01: never port upstream prompt recording/replay; owner does not need usage logs (run usage_log_mode off)'
metadata:
  type: project
  modified: 2026-12-01
---

Owner decisions, 2026-12-01:
- Upstream prompt request recording and replay (cd06612d, b506429e, 0e0c6fa4, 244fe6f4 and follow-ups) is declined. Skip it and its follow-ups in future syncs.
- The owner does not need usage logs. Production should run the admin setting usage_log_mode=off; existing rows can be cleared with the admin DELETE /usage/logs action.

**Why:** production Postgres is a managed 1 GB free plan; the owner wants minimal DB load and no stored prompts. See [[project-upstream-port-gotchas]].
**How to apply:** in upstream syncs mark these as Skipped (owner declined). Don't propose usage-log retention features; recommend usage_log_mode=off instead.
