package database

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestPurgeAPIKeyModelRequestHistoryRemovesOnlyFinishedWindows(t *testing.T) {
	db := newSQLiteTestDB(t)
	ctx := context.Background()
	now := time.Now()
	old := now.Add(-APIKeyModelRequestHistoryRetention - time.Hour).Unix()
	recent := now.Add(-24 * time.Hour).Unix()
	weekAhead := now.Add(3 * 24 * time.Hour).Unix()

	for i, createdAt := range []int64{old, old, recent, now.Unix()} {
		if _, err := db.conn.ExecContext(ctx, `INSERT INTO api_key_model_request_ledger (api_key_id,rule_id,request_id,window_start,created_at) VALUES (1,'r',$1,0,$2)`,
			string(rune('a'+i)), createdAt); err != nil {
			t.Fatal(err)
		}
	}
	// An ended window long ago, a window that ended yesterday, and the running window.
	for i, resetAt := range []int64{old, recent, weekAhead} {
		if _, err := db.conn.ExecContext(ctx, `INSERT INTO api_key_model_request_counters (api_key_id,rule_id,window_start,reset_at,used_requests) VALUES (1,'r',$1,$2,5)`,
			int64(i), resetAt); err != nil {
			t.Fatal(err)
		}
	}

	ledger, counters, err := db.PurgeAPIKeyModelRequestHistory(ctx, now, 100)
	if err != nil {
		t.Fatal(err)
	}
	if ledger != 2 || counters != 1 {
		t.Fatalf("purged %d ledger and %d counter rows, want 2 and 1", ledger, counters)
	}
	var ledgerLeft, countersLeft int
	if err := db.conn.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM api_key_model_request_ledger), (SELECT COUNT(*) FROM api_key_model_request_counters)`).Scan(&ledgerLeft, &countersLeft); err != nil {
		t.Fatal(err)
	}
	if ledgerLeft != 2 || countersLeft != 2 {
		t.Fatalf("left %d ledger and %d counter rows, want 2 and 2 (recent and running windows stay)", ledgerLeft, countersLeft)
	}
}

// Run against an empty disposable database, as for the other PostgreSQL tests.
func TestPurgeAPIKeyModelRequestHistoryPostgres(t *testing.T) {
	dsn := os.Getenv("CODEX2API_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("CODEX2API_TEST_POSTGRES_DSN is not set")
	}
	db, err := New("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	const keyID = 987654321
	// Deferred after db.Close so it runs first, while the connection is still open.
	cleanup := func() {
		_, _ = db.conn.ExecContext(context.Background(), `DELETE FROM api_key_model_request_ledger WHERE api_key_id=$1`, keyID)
		_, _ = db.conn.ExecContext(context.Background(), `DELETE FROM api_key_model_request_counters WHERE api_key_id=$1`, keyID)
	}
	cleanup()
	defer cleanup()
	now := time.Now()
	old := now.Add(-APIKeyModelRequestHistoryRetention - time.Hour).Unix()
	for _, row := range []struct {
		id        string
		createdAt int64
	}{{"old-1", old}, {"old-2", old}, {"new", now.Unix()}} {
		if _, err := db.conn.ExecContext(ctx, `INSERT INTO api_key_model_request_ledger (api_key_id,rule_id,request_id,window_start,created_at) VALUES ($1,'r',$2,0,$3)`, keyID, row.id, row.createdAt); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.conn.ExecContext(ctx, `INSERT INTO api_key_model_request_counters (api_key_id,rule_id,window_start,reset_at,used_requests) VALUES ($1,'r',1,$2,5), ($1,'r',2,$3,5)`, keyID, old, now.Add(24*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	ledger, counters, err := db.PurgeAPIKeyModelRequestHistory(ctx, now, 100)
	if err != nil {
		t.Fatal(err)
	}
	if ledger < 2 || counters < 1 {
		t.Fatalf("purged %d ledger and %d counter rows, want at least 2 and 1", ledger, counters)
	}
	var ledgerLeft, countersLeft int
	if err := db.conn.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM api_key_model_request_ledger WHERE api_key_id=$1), (SELECT COUNT(*) FROM api_key_model_request_counters WHERE api_key_id=$1)`, keyID).Scan(&ledgerLeft, &countersLeft); err != nil {
		t.Fatal(err)
	}
	if ledgerLeft != 1 || countersLeft != 1 {
		t.Fatalf("left %d ledger and %d counter rows, want 1 and 1", ledgerLeft, countersLeft)
	}
}

func TestPurgeAPIKeyModelRequestHistoryHonorsBatchLimit(t *testing.T) {
	db := newSQLiteTestDB(t)
	ctx := context.Background()
	now := time.Now()
	old := now.Add(-APIKeyModelRequestHistoryRetention - time.Hour).Unix()
	for i := 0; i < 5; i++ {
		if _, err := db.conn.ExecContext(ctx, `INSERT INTO api_key_model_request_ledger (api_key_id,rule_id,request_id,window_start,created_at) VALUES (1,'r',$1,0,$2)`,
			string(rune('a'+i)), old); err != nil {
			t.Fatal(err)
		}
	}
	ledger, _, err := db.PurgeAPIKeyModelRequestHistory(ctx, now, 3)
	if err != nil {
		t.Fatal(err)
	}
	if ledger != 3 {
		t.Fatalf("purged %d rows with limit 3, want 3", ledger)
	}
}
