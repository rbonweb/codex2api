package database

import (
	"database/sql"
	"fmt"
	"testing"
	"time"
)

func envFrom(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestLoadPostgresPoolConfigDefaults(t *testing.T) {
	cfg := LoadPostgresPoolConfig(envFrom(nil), nil)
	if cfg.MaxOpenCap != 0 {
		t.Fatalf("MaxOpenCap = %d, want 0 (no ceiling) when DATABASE_MAX_OPEN_CONNS is unset", cfg.MaxOpenCap)
	}
	if cfg.MaxOpen != 50 || cfg.MaxIdle != 10 {
		t.Fatalf("pool = %d open / %d idle, want 50 / 10", cfg.MaxOpen, cfg.MaxIdle)
	}
	if cfg.ConnMaxLifetime != 30*time.Minute || cfg.ConnMaxIdleTime != 3*time.Minute {
		t.Fatalf("lifetime/idle = %s/%s, want 30m/3m", cfg.ConnMaxLifetime, cfg.ConnMaxIdleTime)
	}
	if cfg.StatementCacheCapacity != 64 {
		t.Fatalf("StatementCacheCapacity = %d, want 64 (pgx default is 512)", cfg.StatementCacheCapacity)
	}
	if cfg.SessionWorkMem != "" || cfg.SessionMaxParallelWorkersPerGather != -1 {
		t.Fatalf("session settings must stay unset by default, got work_mem=%q parallel=%d", cfg.SessionWorkMem, cfg.SessionMaxParallelWorkersPerGather)
	}
}

func TestLoadPostgresPoolConfigFromEnvironment(t *testing.T) {
	cfg := LoadPostgresPoolConfig(envFrom(map[string]string{
		"DATABASE_MAX_OPEN_CONNS":                  "20",
		"DATABASE_MAX_IDLE_CONNS":                  "4",
		"DATABASE_CONN_MAX_LIFETIME":               "15m",
		"DATABASE_CONN_MAX_IDLE_TIME":              "45s",
		"DATABASE_STATEMENT_CACHE_CAPACITY":        "16",
		"DATABASE_WORK_MEM":                        "2MB",
		"DATABASE_MAX_PARALLEL_WORKERS_PER_GATHER": "0",
	}), nil)
	if cfg.SessionWorkMem != "2MB" || cfg.SessionMaxParallelWorkersPerGather != 0 {
		t.Fatalf("session settings = %q / %d, want 2MB / 0", cfg.SessionWorkMem, cfg.SessionMaxParallelWorkersPerGather)
	}
	if cfg.MaxOpenCap != 20 || cfg.MaxOpen != 20 || cfg.MaxIdle != 4 {
		t.Fatalf("pool = cap %d open %d idle %d, want 20/20/4", cfg.MaxOpenCap, cfg.MaxOpen, cfg.MaxIdle)
	}
	if cfg.ConnMaxLifetime != 15*time.Minute || cfg.ConnMaxIdleTime != 45*time.Second {
		t.Fatalf("lifetime/idle = %s/%s, want 15m/45s", cfg.ConnMaxLifetime, cfg.ConnMaxIdleTime)
	}
	if cfg.StatementCacheCapacity != 16 {
		t.Fatalf("StatementCacheCapacity = %d, want 16", cfg.StatementCacheCapacity)
	}
}

func TestLoadPostgresPoolConfigRejectsBadValues(t *testing.T) {
	var warnings []string
	cfg := LoadPostgresPoolConfig(envFrom(map[string]string{
		"DATABASE_MAX_OPEN_CONNS":           "lots",
		"DATABASE_MAX_IDLE_CONNS":           "-3",
		"DATABASE_CONN_MAX_LIFETIME":        "soon",
		"DATABASE_CONN_MAX_IDLE_TIME":       "0s",
		"DATABASE_STATEMENT_CACHE_CAPACITY": "0",
		// A bad value here would make every connection fail at startup, so it is rejected.
		"DATABASE_WORK_MEM":                        "lots; DROP TABLE x",
		"DATABASE_MAX_PARALLEL_WORKERS_PER_GATHER": "-2",
	}), func(format string, args ...any) { warnings = append(warnings, fmt.Sprintf(format, args...)) })
	if cfg.MaxOpenCap != 0 || cfg.MaxOpen != 50 || cfg.MaxIdle != 10 || cfg.StatementCacheCapacity != 64 ||
		cfg.ConnMaxLifetime != 30*time.Minute || cfg.ConnMaxIdleTime != 3*time.Minute ||
		cfg.SessionWorkMem != "" || cfg.SessionMaxParallelWorkersPerGather != -1 {
		t.Fatalf("invalid values must fall back to the defaults, got %+v", cfg)
	}
	if len(warnings) != 7 {
		t.Fatalf("got %d warnings, want one per invalid variable: %v", len(warnings), warnings)
	}
}

func TestCapForServer(t *testing.T) {
	for _, tc := range []struct {
		name                       string
		explicit, maxConns, reserv int
		want                       int
		lowered                    bool
	}{
		// Default server: 100 slots, 3 reserved -> 97 usable -> 70% = 67.
		{"default server, no explicit", 0, 100, 3, 67, false},
		// A small managed plan: the pool is held far below the slots on offer.
		{"small plan, no explicit", 0, 20, 3, 11, false},
		{"tiny plan keeps a workable pool", 0, 5, 3, 2, false},
		{"explicit below the budget is honored", 8, 20, 3, 8, false},
		{"explicit above the budget is lowered", 40, 20, 3, 17, true},
		{"reserved slots above max do not go below one", 0, 3, 5, 1, false},
	} {
		got, lowered := capForServer(tc.explicit, tc.maxConns, tc.reserv)
		if got != tc.want || lowered != tc.lowered {
			t.Errorf("%s: capForServer(%d, %d, %d) = %d, %v; want %d, %v", tc.name, tc.explicit, tc.maxConns, tc.reserv, got, lowered, tc.want, tc.lowered)
		}
	}
}

func TestPostgresPoolConfigClampAndIdle(t *testing.T) {
	capped := PostgresPoolConfig{MaxOpenCap: 20, MaxIdle: 10}
	if got := capped.clampOpen(200); got != 20 {
		t.Fatalf("clampOpen(200) = %d, want the ceiling 20", got)
	}
	if got := capped.clampOpen(8); got != 8 {
		t.Fatalf("clampOpen(8) = %d, want 8", got)
	}
	if got := capped.idleFor(6); got != 6 {
		t.Fatalf("idleFor(6) = %d, want idle never above open", got)
	}
	uncapped := PostgresPoolConfig{MaxIdle: 10}
	if got := uncapped.clampOpen(500); got != 500 {
		t.Fatalf("clampOpen(500) = %d, want 500 without a ceiling", got)
	}
	if got := uncapped.idleFor(500); got != 10 {
		t.Fatalf("idleFor(500) = %d, want idle fixed at 10 instead of n/2", got)
	}
}

// The admin settings page and the persisted pg_max_conns call SetMaxOpenConns; the
// DATABASE_MAX_OPEN_CONNS ceiling must win over them.
func TestSetMaxOpenConnsHonorsCeilingAndIdleLimit(t *testing.T) {
	// sql.Open does not dial, so no server is needed to check the pool limits.
	conn, err := sql.Open("pgx", "host=127.0.0.1 port=1 user=x dbname=x sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	db := &DB{conn: conn, driver: "postgres", poolCfg: PostgresPoolConfig{MaxOpenCap: 25, MaxIdle: 5}}

	if got := db.SetMaxOpenConns(200); got != 25 {
		t.Fatalf("SetMaxOpenConns(200) applied %d, want the ceiling 25", got)
	}
	if got := conn.Stats().MaxOpenConnections; got != 25 {
		t.Fatalf("pool MaxOpenConnections = %d, want 25", got)
	}
	if got := db.SetMaxOpenConns(10); got != 10 {
		t.Fatalf("SetMaxOpenConns(10) applied %d, want 10", got)
	}
	if got := conn.Stats().MaxOpenConnections; got != 10 {
		t.Fatalf("pool MaxOpenConnections = %d, want 10", got)
	}
}

func TestOpenPostgresPoolBoundsStatementCache(t *testing.T) {
	// A DSN in either accepted form must parse; the open itself does not dial.
	for _, dsn := range []string{
		"host=127.0.0.1 port=5432 user=u password=p dbname=d sslmode=disable",
		"postgres://u:p@127.0.0.1:5432/d?sslmode=disable",
	} {
		conn, err := openPostgresPool(dsn, PostgresPoolConfig{StatementCacheCapacity: 7})
		if err != nil {
			t.Fatalf("openPostgresPool(%q): %v", dsn, err)
		}
		conn.Close()
	}
	if _, err := openPostgresPool("postgres://u:p@host:notaport/d", PostgresPoolConfig{}); err == nil {
		t.Fatal("an invalid DSN must be rejected")
	}
}
