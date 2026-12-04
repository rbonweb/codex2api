---
name: 'Production moved off Aiven; no data migration'
description: 'Owner 2026-12-04: codex2api now runs self-hosted with its own Postgres; Aiven is no longer used and its data was not migrated'
metadata:
  type: project
  modified: 2026-12-04
---

Owner decision, 2026-12-04: production codex2api moved from the Aiven free-plan Postgres to a self-hosted Docker stack with its own Postgres 18 and Redis, on Asia/Kolkata time. Nothing was migrated from Aiven. The new database started empty, and accounts and API keys are re-added in the admin.

**Why:** the owner no longer needs Aiven, and its 1 GB memory limit was the original problem.
**How to apply:** don't offer Aiven migrations or Aiven-specific tuning. The Postgres memory fixes stay in the code for any small server. See [[project-owner-decisions-logs-replay]].
