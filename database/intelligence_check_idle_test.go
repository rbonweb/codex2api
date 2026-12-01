package database

import (
	"context"
	"testing"
	"time"

	ic "github.com/codex2api/internal/intelligencecheck"
)

func TestIntelligenceChecksIdleOnlyWhenDisabledAndNothingActive(t *testing.T) {
	db := intelligenceDB(t)
	ctx := context.Background()

	idle, err := db.IntelligenceChecksIdle(ctx)
	if err != nil || !idle {
		t.Fatalf("fresh install (checks disabled, no runs): idle=%v err=%v, want idle", idle, err)
	}

	// A queued manual run needs the runner even though automatic checks are off.
	id := intelligenceAccount(t, db)
	if _, err := db.EnqueueIntelligenceChecks(ctx, []int64{id}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if idle, err = db.IntelligenceChecksIdle(ctx); err != nil || idle {
		t.Fatalf("queued run: idle=%v err=%v, want not idle", idle, err)
	}

	// Once the run has finished the runner is idle again.
	run, err := db.ClaimIntelligenceCheck(ctx, "worker", time.Now(), time.Minute)
	if err != nil || run == nil {
		t.Fatalf("claim: %v %v", run, err)
	}
	if idle, err = db.IntelligenceChecksIdle(ctx); err != nil || idle {
		t.Fatalf("running run: idle=%v err=%v, want not idle", idle, err)
	}
	if ok, err := db.FinishIntelligenceCheck(ctx, run.ID, "worker", ic.Observation{Complete: true, Output: "21", DurationMS: 1}, time.Now()); err != nil || !ok {
		t.Fatalf("finish: %v %v", ok, err)
	}
	if idle, err = db.IntelligenceChecksIdle(ctx); err != nil || !idle {
		t.Fatalf("after finish: idle=%v err=%v, want idle", idle, err)
	}

	// Enabling the automatic checks always needs the runner.
	s, err := db.GetIntelligenceCheckSettings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	s.Enabled = true
	if _, err := db.SaveIntelligenceCheckSettings(ctx, s); err != nil {
		t.Fatal(err)
	}
	if idle, err = db.IntelligenceChecksIdle(ctx); err != nil || idle {
		t.Fatalf("enabled: idle=%v err=%v, want not idle", idle, err)
	}
}
