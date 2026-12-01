package database

import (
	"context"
	"fmt"
	"os"
	"testing"
)

// DATABASE_STATEMENT_CACHE_CAPACITY must reach pgx: distinct statements beyond the
// capacity are evicted and deallocated on the server instead of piling up.
func TestOpenPostgresPoolBoundsPreparedStatements(t *testing.T) {
	dsn := os.Getenv("CODEX2API_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("CODEX2API_TEST_POSTGRES_DSN is not set")
	}
	conn, err := openPostgresPool(dsn, PostgresPoolConfig{StatementCacheCapacity: 5})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := context.Background()
	c, err := conn.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	for i := 0; i < 40; i++ {
		var out int
		if err := c.QueryRowContext(ctx, fmt.Sprintf("SELECT %d + $1::int", i), 1).Scan(&out); err != nil {
			t.Fatal(err)
		}
	}
	var prepared int
	if err := c.QueryRowContext(ctx, `SELECT count(*) FROM pg_prepared_statements`).Scan(&prepared); err != nil {
		t.Fatal(err)
	}
	// Capacity 5 plus the statement of this very query; the pgx default of 512 would keep all 41.
	if prepared > 7 {
		t.Fatalf("backend holds %d prepared statements, want at most the configured capacity of 5 (+ the counting query)", prepared)
	}
}

// The session settings reach the server as startup parameters (they work on managed plans
// where the server configuration cannot be changed), and the pool ceiling is read from the
// server's own connection limits.
func TestPostgresPoolSessionSettingsAndServerCeiling(t *testing.T) {
	dsn := os.Getenv("CODEX2API_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("CODEX2API_TEST_POSTGRES_DSN is not set")
	}
	cfg := PostgresPoolConfig{StatementCacheCapacity: 8, SessionWorkMem: "3MB", SessionMaxParallelWorkersPerGather: 0}
	conn, err := openPostgresPool(dsn, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	ctx := context.Background()
	var workMem, parallel, appName string
	if err := conn.QueryRowContext(ctx, `SELECT current_setting('work_mem'), current_setting('max_parallel_workers_per_gather'), current_setting('application_name')`).Scan(&workMem, &parallel, &appName); err != nil {
		t.Fatal(err)
	}
	if workMem != "3MB" || parallel != "0" {
		t.Fatalf("session settings = work_mem %q, max_parallel_workers_per_gather %q, want 3MB and 0", workMem, parallel)
	}
	if appName != "codex2api" {
		t.Fatalf("application_name = %q, want codex2api so pg_stat_activity identifies the gateway", appName)
	}

	adapted := cfg.adaptToServer(ctx, conn, t.Logf)
	var maxConns int
	if err := conn.QueryRowContext(ctx, `SELECT current_setting('max_connections')::int`).Scan(&maxConns); err != nil {
		t.Fatal(err)
	}
	if adapted.MaxOpenCap <= 0 || adapted.MaxOpenCap >= maxConns {
		t.Fatalf("pool ceiling = %d with max_connections=%d, want a positive value below it", adapted.MaxOpenCap, maxConns)
	}
	cfg.MaxOpenCap = maxConns * 10
	if lowered := cfg.adaptToServer(ctx, conn, t.Logf); lowered.MaxOpenCap >= maxConns {
		t.Fatalf("explicit ceiling %d must be lowered below max_connections=%d, got %d", cfg.MaxOpenCap, maxConns, lowered.MaxOpenCap)
	}
}

// The usage-log flush builds one SQL text per batch size. With pgx's default statement
// cache every size became a server-side prepared statement in the backend process:
// measured on PostgreSQL 18, flushing batch sizes 1..200 left 402 prepared statements and
// about 467 MB in one backend. The flush path must keep the backend flat instead.
//
// Needs CODEX2API_TEST_POSTGRES_DSN (an empty disposable database); skipped otherwise.
func TestUsageLogFlushKeepsBackendStatementCacheFlat(t *testing.T) {
	dsn := os.Getenv("CODEX2API_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("CODEX2API_TEST_POSTGRES_DSN is not set")
	}
	db, err := New("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	close(db.logStop)
	db.logWg.Wait()
	defer db.conn.Close()

	// New() leaves pooled connections whose statement caches hold the migration queries.
	// Use a fresh pool (same settings as production) and pin one connection of it, so
	// every statement lands in one backend process that starts empty.
	fresh, err := openPostgresPool(dsn, LoadPostgresPoolConfig(os.Getenv, t.Logf))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	db = &DB{conn: fresh, driver: "postgres"}
	ctx := context.Background()
	c, err := fresh.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	const sizes = 60
	for n := 1; n <= sizes; n++ {
		tx, err := c.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		batch := make([]usageLogEntry, n)
		for i := range batch {
			batch[i] = usageLogEntry{Endpoint: "/v1/responses", Model: "gpt-5.4", StatusCode: 200, TotalTokens: 10}
		}
		ids, err := db.batchInsertLogsChunk(ctx, tx, batch)
		if err != nil {
			t.Fatalf("insert of %d rows: %v", n, err)
		}
		if len(ids) != n {
			t.Fatalf("insert of %d rows returned %d ids", n, len(ids))
		}
		if err := db.applyUsageHourlyRollupWithExec(ctx, tx, ids); err != nil {
			t.Fatalf("hourly rollup of %d rows: %v", n, err)
		}
		// Roll back so the test leaves no usage rows or rollup counts behind.
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
	}

	var prepared int
	var backendBytes int64
	if err := c.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM pg_prepared_statements),
		(SELECT COALESCE(sum(total_bytes), 0) FROM pg_backend_memory_contexts)`).Scan(&prepared, &backendBytes); err != nil {
		t.Fatal(err)
	}
	// Before the fix this was one prepared statement per batch size (60+) and tens of MB.
	if prepared > 8 {
		t.Fatalf("backend holds %d prepared statements after %d different batch sizes; the flush path must not cache one per size", prepared, sizes)
	}
	if backendBytes > 16<<20 {
		t.Fatalf("backend memory contexts hold %.1f MB after %d different batch sizes, want a flat footprint", float64(backendBytes)/(1<<20), sizes)
	}
}
