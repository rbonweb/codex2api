package admin

import (
	"context"
	"log"
	"time"
)

const (
	apiKeyModelRequestHistoryCheckInterval = time.Hour
	apiKeyModelRequestHistoryBatch         = 5000
	// Bounds one pass so a large backlog is worked off over several hours, not in one burst.
	apiKeyModelRequestHistoryMaxBatches = 20
)

// StartAPIKeyModelRequestHistoryCleanup removes finished per-model request windows and
// their per-request ledger rows once an hour. The data is dead after its window ends, so
// this needs no setting; see database.APIKeyModelRequestHistoryRetention.
func (h *Handler) StartAPIKeyModelRequestHistoryCleanup(ctx context.Context) {
	if h == nil || h.db == nil {
		return
	}
	go func() {
		// Start a few minutes after boot so the cleanup does not compete with startup work.
		timer := time.NewTimer(3 * time.Minute)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				h.purgeAPIKeyModelRequestHistory(ctx)
				timer.Reset(apiKeyModelRequestHistoryCheckInterval)
			}
		}
	}()
}

func (h *Handler) purgeAPIKeyModelRequestHistory(ctx context.Context) {
	var ledgerTotal, counterTotal int64
	for i := 0; i < apiKeyModelRequestHistoryMaxBatches && ctx.Err() == nil; i++ {
		runCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
		ledger, counters, err := h.db.PurgeAPIKeyModelRequestHistory(runCtx, time.Now(), apiKeyModelRequestHistoryBatch)
		cancel()
		ledgerTotal += ledger
		counterTotal += counters
		if err != nil {
			log.Printf("[model-request-history] cleanup failed: %v", err)
			break
		}
		if ledger < apiKeyModelRequestHistoryBatch && counters < apiKeyModelRequestHistoryBatch {
			break
		}
	}
	if ledgerTotal+counterTotal > 0 {
		log.Printf("[model-request-history] removed %d ledger rows and %d counter rows of finished windows", ledgerTotal, counterTotal)
	}
}
