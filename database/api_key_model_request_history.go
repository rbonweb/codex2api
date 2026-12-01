package database

import (
	"context"
	"time"
)

// APIKeyModelRequestHistoryRetention is how long finished per-model request windows are
// kept. A window is at most seven days long (see APIKeyModelRequestWindow), and only the
// window that contains "now" is ever read or charged, so anything that ended more than
// this long ago is dead data. Without cleanup these two tables gained one ledger row per
// matching request, forever.
const APIKeyModelRequestHistoryRetention = 14 * 24 * time.Hour

// PurgeAPIKeyModelRequestHistory deletes at most limit expired rows from each of
// api_key_model_request_ledger (by created_at) and api_key_model_request_counters (by the
// end of the window, reset_at). It returns the number of rows removed from each table.
// Call it repeatedly while it reports a full batch.
func (db *DB) PurgeAPIKeyModelRequestHistory(ctx context.Context, now time.Time, limit int) (ledger int64, counters int64, err error) {
	if db == nil || db.conn == nil {
		return 0, 0, nil
	}
	if limit <= 0 || limit > 10000 {
		limit = 10000
	}
	cutoff := now.Add(-APIKeyModelRequestHistoryRetention).Unix()
	res, err := db.conn.ExecContext(ctx, `DELETE FROM api_key_model_request_ledger WHERE (api_key_id, rule_id, request_id) IN (
		SELECT api_key_id, rule_id, request_id FROM api_key_model_request_ledger WHERE created_at < $1 LIMIT $2)`, cutoff, limit)
	if err != nil {
		return 0, 0, err
	}
	if ledger, err = res.RowsAffected(); err != nil {
		return 0, 0, err
	}
	res, err = db.conn.ExecContext(ctx, `DELETE FROM api_key_model_request_counters WHERE (api_key_id, rule_id, window_start) IN (
		SELECT api_key_id, rule_id, window_start FROM api_key_model_request_counters WHERE reset_at < $1 LIMIT $2)`, cutoff, limit)
	if err != nil {
		return ledger, 0, err
	}
	counters, err = res.RowsAffected()
	return ledger, counters, err
}
