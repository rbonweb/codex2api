---
name: 'Running the Postgres-gated database tests'
description: 'How to run ./database with CODEX2API_TEST_POSTGRES_DSN and which 5 tests fail on main from shared-DB pollution'
metadata:
  type: reference
  modified: 2026-12-01
---

Run go test ./database in a golang:1.26.11 container on a docker network with a postgres:18 container, with CODEX2API_TEST_POSTGRES_DSN pointing at a freshly created database per run. Five tests fail in a whole-package run on main as well as on merged branches because tests share one database: TestCodexOnlyMigrationPostgres, TestGPTImage25UsagePersistencePostgres, TestImageUserBillingPersistencePostgres, TestOutputGuardSettingsConcurrentDisjointUpdatesDoNotLoseChanges, TestOutputGuardSettingsRestoreAllDefaults. Each passes when run alone on a fresh database, except the two image tests also interfere with each other (run them one per database). Why: a red whole-package run is not a regression until these five are ruled out. How to apply: compare against a git archive of main run the same way. main.go embeds frontend/dist, so run npm run build in frontend (node:22) before go build or go vet.
