package database

import "context"

// IntelligenceChecksIdle reports whether a runner tick has nothing to do: the automatic
// checks are disabled and no run is queued or running. The runner ticks every second, and
// each tick otherwise opens three write transactions that lock the settings row
// (SELECT ... FOR UPDATE) even on a gateway that never enabled the feature. This read takes
// no row lock and uses idx_intelligence_queue.
//
// Skipping is exact: with the feature disabled, EnqueueDueIntelligenceChecks returns before
// it enqueues anything, and lease expiry and claiming only act on queued or running rows
// (manual runs are queued rows).
func (db *DB) IntelligenceChecksIdle(ctx context.Context) (bool, error) {
	s, err := db.GetIntelligenceCheckSettings(ctx)
	if err != nil {
		return false, err
	}
	if s.Enabled {
		return false, nil
	}
	var active int
	err = db.conn.QueryRowContext(ctx, `SELECT COUNT(*) FROM (SELECT 1 FROM intelligence_check_runs WHERE status IN ('queued','running') LIMIT 1) t`).Scan(&active)
	if err != nil {
		return false, err
	}
	return active == 0, nil
}
