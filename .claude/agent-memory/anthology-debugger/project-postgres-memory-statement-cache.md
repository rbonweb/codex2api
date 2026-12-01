---
name: 'Postgres backend memory comes from pgx statement cache'
description: 'Why codex2api Postgres hit 1 GB RAM and how to test DB changes in Docker'
metadata:
  type: project
  modified: 2026-12-01
---

Root cause found 2026-12-01: the usage-log batch INSERT (database/postgres.go batchInsertLogsChunk) and the hourly rollup upsert built a new SQL text per batch size, and pgx stdlib caches every text as a server prepared statement per connection (default 512). Measured: 402 prepared statements = about 467 MB in one backend. Fixed with QueryExecModeExec as first arg, ANY($1) array, cache capacity 64, bounded pool (database/postgres_pool.go).
**Why:** production Postgres is an Aiven free plan (about 1 GB, few connections, server settings not tunable), so fixes must be app-side and diagnostics are psql only.
**How to apply:** new variable-length SQL on Postgres must use one array parameter or QueryExecModeExec. To test: run a postgres:18-alpine container and a golang:1.26.11 container on one docker network, set CODEX2API_TEST_POSTGRES_DSN to the URL form of the connection string (scheme postgres, sslmode=disable; some tests parse it as a URL) and use a fresh empty database per run, because tests that count rows fail on a shared database. Building the root package needs a placeholder frontend/dist/index.html (not committed).
