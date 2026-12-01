# PostgreSQL memory on a small server

This page explains what the gateway does to keep PostgreSQL small, which settings you can change, and the read-only queries that show what a running database is doing. It applies to a self-hosted PostgreSQL and to a managed plan with about 1 GB of RAM, such as the Aiven free plan. On a managed plan you cannot change server settings such as `shared_buffers`, so everything the gateway needs is controlled from the application side.

## Where PostgreSQL memory goes

Every connection is a separate server process. A process holds its own copies of catalog data and, with the pgx driver the gateway uses, up to 512 server-side prepared statements, one per distinct SQL text. Before this change the usage-log writer produced a different SQL text for every batch size (an insert of 1 row, of 2 rows, up to 200 rows or more), so each pooled connection slowly collected hundreds of large prepared statements. A measurement on PostgreSQL 18 with batch sizes 1 to 200 on one connection:

| | prepared statements | backend memory |
|---|---|---|
| before | 402 | about 467 MB |
| statement cache limited to 64, nothing else changed | 65 | about 137 MB |
| after (this change) | 3 | about 2.7 MB |

With a pool of up to 50 connections, no limit on idle connections that lasted 30 minutes, and connections living an hour, a 1 GB server runs out of memory.

## What the gateway does now

- One connection pool serves the whole application. Nothing else opens its own PostgreSQL connection. At most one pooled connection is held for up to an hour at startup for an online index build, and it is taken from the same pool.
- On startup the gateway reads `max_connections` and the reserved slots from the server and limits the pool to 70 percent of what the server offers to normal users. A plan that allows 20 connections gets a pool of at most 11. `DATABASE_MAX_OPEN_CONNS` overrides this, but never above what the server offers. The admin setting `pg_max_conns` can lower the pool further and cannot raise it above the ceiling.
- Idle connections are limited and short-lived (10 idle, closed after 3 minutes idle, replaced after 30 minutes), so a quiet gateway returns the memory to the server.
- The prepared statement cache holds 64 statements instead of 512, and the usage-log writer no longer prepares its variable-size statements at all.
- Sessions identify themselves with `application_name = codex2api`.
- Finished per-model request windows of API keys (`api_key_model_request_ledger`, `api_key_model_request_counters`) are deleted after 14 days. They gained a row per request and were never removed.
- The automatic intelligence check runner no longer opens three locking write transactions every second when the feature is disabled and no check is queued.

## Settings

Set these in `.env` (or the environment of the gateway). All are optional.

| Variable | Default | Meaning |
|---|---|---|
| `DATABASE_MAX_OPEN_CONNS` | derived from the server, see above | Hard ceiling for the pool. On the Aiven free plan start with 8. |
| `DATABASE_MAX_IDLE_CONNS` | `10` | Idle connections kept open. |
| `DATABASE_CONN_MAX_LIFETIME` | `30m` | Connections are replaced after this time. |
| `DATABASE_CONN_MAX_IDLE_TIME` | `3m` | Idle connections are closed after this time. |
| `DATABASE_STATEMENT_CACHE_CAPACITY` | `64` | Prepared statements cached per connection (pgx default: 512). |
| `DATABASE_WORK_MEM` | server default | Per-session `work_mem`, for example `2MB`. Lower values use less memory per sort or hash and spill to disk sooner. |
| `DATABASE_MAX_PARALLEL_WORKERS_PER_GATHER` | server default | Set to `0` to stop one query from starting extra worker processes. |

Notes:

- A connection pooler in transaction mode (PgBouncer) does not work with prepared statements and is not supported by the gateway. Connect to PostgreSQL directly.
- If the gateway runs more than once (for example during a rolling restart) each instance has its own pool. Leave room for that.
- Image jobs: with `IMAGE_JOB_WORKERS=N` every worker polls the database once per second. Keep N small on a small database.
- Usage logs are the largest table and are kept forever. The admin setting `usage_log_mode` set to `errors` stores only failed requests, and `off` stores none. API key quotas still count every request, but the usage pages and totals then cover only the stored rows. Deleting old rows is not automated: the hourly rollup and several API key usage pages read `usage_logs`, so it needs a decision from the owner.

## Self-hosted PostgreSQL from `docker-compose.yml`

The compose files start PostgreSQL with settings sized for a server of about 1 GB that also runs the gateway and Redis. Override any of them in `.env`:

| Variable | Default | A server with 4 GB or more |
|---|---|---|
| `POSTGRES_SHARED_BUFFERS` | `128MB` | `1GB` |
| `POSTGRES_WORK_MEM` | `4MB` | `8MB` to `16MB` |
| `POSTGRES_MAINTENANCE_WORK_MEM` | `32MB` | `256MB` |
| `POSTGRES_EFFECTIVE_CACHE_SIZE` | `512MB` | `3GB` |
| `POSTGRES_MAX_CONNECTIONS` | `100` | `100` |
| `POSTGRES_AUTOVACUUM_MAX_WORKERS` | `2` | `3` |
| `POSTGRES_MAX_PARALLEL_WORKERS_PER_GATHER` | `0` | `2` |
| `POSTGRES_MAX_PARALLEL_MAINTENANCE_WORKERS` | `0` | `2` |

Recreate the database container to apply them (`docker compose up -d`). For a hard memory ceiling uncomment `mem_limit` in the postgres service; pick a value well above `shared_buffers` plus the pool size times about 10 MB, or the kernel kills the database.

## Read-only diagnostics

Run these with `psql` against the service URI (on Aiven, the Service URI from the console). Nothing here changes data.

```sh
psql "postgres://USER:PASSWORD@HOST:PORT/DBNAME?sslmode=require"
```

### 1. Connections against the limit

```sql
SELECT current_setting('max_connections')::int                 AS max_connections,
       current_setting('superuser_reserved_connections')::int  AS superuser_reserved,
       count(*) FILTER (WHERE backend_type = 'client backend')  AS client_backends,
       count(*)                                                 AS all_processes
FROM pg_stat_activity;
```

If `client_backends` is close to `max_connections - superuser_reserved`, the pool is too large for the plan. The gateway now stays at or below 70 percent of that number.

### 2. Who holds the connections, and in what state

```sql
SELECT coalesce(nullif(application_name, ''), '(none)') AS application,
       usename, client_addr, state, wait_event_type, wait_event, count(*)
FROM pg_stat_activity
WHERE backend_type = 'client backend'
GROUP BY 1, 2, 3, 4, 5, 6
ORDER BY count(*) DESC;
```

After this change the gateway shows as `codex2api`. Before it, its sessions have an empty application name. Many `idle` rows mean connections kept open for no reason; `active` rows show running queries. Several `client_addr` values mean more than one gateway instance.

### 3. Other server processes

```sql
SELECT backend_type, count(*) FROM pg_stat_activity GROUP BY 1 ORDER BY 2 DESC;
```

`parallel worker` rows mean queries are starting extra processes (see `DATABASE_MAX_PARALLEL_WORKERS_PER_GATHER`).

### 4. Sessions idle in a transaction, and long queries

```sql
SELECT pid, usename, application_name, state,
       now() - xact_start   AS transaction_age,
       now() - state_change AS in_state_for,
       left(query, 120)     AS last_query
FROM pg_stat_activity
WHERE state IN ('idle in transaction', 'idle in transaction (aborted)')
ORDER BY xact_start;

SELECT pid, application_name, now() - query_start AS running_for, wait_event_type, wait_event, left(query, 120) AS query
FROM pg_stat_activity
WHERE state = 'active' AND pid <> pg_backend_pid() AND now() - query_start > interval '10 seconds'
ORDER BY query_start;
```

The gateway rolls every transaction back on error, so a row that stays for minutes in the first query is a finding to report.

### 5. Memory-related settings

```sql
SELECT name, setting, unit, source
FROM pg_settings
WHERE name IN ('shared_buffers', 'work_mem', 'maintenance_work_mem', 'autovacuum_work_mem',
               'effective_cache_size', 'temp_buffers', 'max_connections', 'max_worker_processes',
               'max_parallel_workers', 'max_parallel_workers_per_gather', 'autovacuum_max_workers',
               'track_activity_query_size', 'huge_pages', 'idle_session_timeout',
               'idle_in_transaction_session_timeout')
ORDER BY name;

SHOW shared_buffers;
SHOW work_mem;
SHOW max_connections;
```

`source` is `session` for values the gateway sets itself (`DATABASE_WORK_MEM`, `DATABASE_MAX_PARALLEL_WORKERS_PER_GATHER`) and `configuration file` or `override` for server values.

### 6. Largest tables and indexes

```sql
SELECT n.nspname AS schema, c.relname AS table,
       pg_size_pretty(pg_total_relation_size(c.oid)) AS total,
       pg_size_pretty(pg_relation_size(c.oid))       AS heap,
       pg_size_pretty(pg_indexes_size(c.oid))        AS indexes,
       c.reltuples::bigint                           AS estimated_rows
FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind = 'r' AND n.nspname NOT IN ('pg_catalog', 'information_schema', 'pg_toast')
ORDER BY pg_total_relation_size(c.oid) DESC
LIMIT 15;

SELECT schemaname, relname AS table, indexrelname AS index,
       pg_size_pretty(pg_relation_size(indexrelid)) AS size, idx_scan AS scans
FROM pg_stat_user_indexes
ORDER BY pg_relation_size(indexrelid) DESC
LIMIT 15;

SELECT relname, n_live_tup, n_dead_tup, last_autovacuum, autovacuum_count
FROM pg_stat_user_tables ORDER BY n_dead_tup DESC LIMIT 10;
```

`usage_logs` is expected at the top. Indexes with `scans = 0` that stay large after weeks are candidates to drop; report them before dropping anything.

### 7. Statement statistics (`pg_stat_statements`)

```sql
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;   -- allowed on Aiven; needs no restart there

-- Top by total time
SELECT calls, round(total_exec_time::numeric) AS total_ms, round(mean_exec_time::numeric, 2) AS mean_ms,
       rows, shared_blks_read, temp_blks_written, left(query, 140) AS query
FROM pg_stat_statements ORDER BY total_exec_time DESC LIMIT 15;

-- Top by number of calls
SELECT calls, round(mean_exec_time::numeric, 3) AS mean_ms, left(query, 140) AS query
FROM pg_stat_statements ORDER BY calls DESC LIMIT 15;

-- Queries that spill to disk (work_mem too small for the query)
SELECT calls, temp_blks_written, left(query, 140) AS query
FROM pg_stat_statements WHERE temp_blks_written > 0 ORDER BY temp_blks_written DESC LIMIT 10;

-- Evidence of the variable-size statement problem: before this change there is one row per batch size
SELECT count(*) AS usage_log_insert_variants, sum(calls) AS calls
FROM pg_stat_statements WHERE query LIKE 'INSERT INTO usage_logs%';
```

Run `SELECT pg_stat_statements_reset();` once before a measurement window if you want clean numbers. If the last query returns dozens or hundreds of variants on the old version, the statement cache problem is confirmed. After the upgrade it should return a single row for new traffic.

### 8. Database-wide counters

```sql
SELECT numbackends, xact_commit, xact_rollback, temp_files, pg_size_pretty(temp_bytes) AS temp_bytes,
       deadlocks, round(100.0 * blks_hit / nullif(blks_hit + blks_read, 0), 2) AS cache_hit_percent
FROM pg_stat_database WHERE datname = current_database();
```

### 9. Per-backend memory (optional, needs a privileged role)

```sql
SELECT pg_log_backend_memory_contexts(pid)
FROM pg_stat_activity
WHERE backend_type = 'client backend' AND pid <> pg_backend_pid()
LIMIT 3;
```

The result goes to the service log, not to the query result. In the Aiven console open the service logs and look for `CacheMemoryContext` and `CachedPlanSource` entries. A few megabytes per backend is normal; hundreds of megabytes is the statement cache problem. If the call is denied, skip this step.

## Reading the Aiven console

- The memory chart can include the operating system page cache, which the kernel fills on purpose and frees when needed. A chart that sits near 100 percent is not by itself a fault.
- A real memory problem shows as: restarts or failovers in the service events, `Out of memory` or `terminated by signal 9` lines in the service logs, `remaining connection slots are reserved` or `too many clients` errors in the gateway log, or latency that climbs together with swap use.
- Compare a quiet hour with a busy hour, and compare before and after the upgrade. After the upgrade the number of `client backends` (query 1) should stay at or below the new pool ceiling, and the memory trend should be flat instead of climbing for an hour and then dropping when connections are recycled.
