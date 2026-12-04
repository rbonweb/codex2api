---
name: 'Fork changes win during upstream syncs'
description: 'Owner 2026-12-04: on upstream sync keep the fork''s own changes and fixes unless upstream''s is clearly better; never silently revert'
metadata:
  type: feedback
  modified: 2026-12-04
---

When syncing upstream, the fork's own changes and fixes win (owner, 2026-12-04). If upstream touches code the fork changed or fixed, keep the fork's behaviour and add only what upstream genuinely improves on top. If upstream fixed the same bug differently, keep the fork's fix unless upstream's is clearly better, and record which and why.

**Why:** the owner made deliberate fork changes and fixes and does not want upstream syncs to undo them.
**How to apply:** check `git log origin/main -- <file>` for fork commits before porting or merging each file. Never silently revert a fork change. List every keep-or-replace call in the sync record and the PR.
