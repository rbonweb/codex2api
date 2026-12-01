package database

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// Every PostgreSQL connection is a separate server process. Each one keeps its own
// catalog caches and, with pgx's default statement cache, up to 512 server-side
// prepared statements. On a small server (1 GB RAM) a large, long-lived pool is
// enough to exhaust memory, so the pool is bounded and tunable from the environment.
const (
	// defaultPostgresMaxOpenConns matches the default of the persisted pg_max_conns
	// setting; the admin setting (or DATABASE_MAX_OPEN_CONNS) takes over after startup.
	defaultPostgresMaxOpenConns = 50
	// Idle connections are kept few and short-lived so that a quiet gateway hands
	// the backend memory back to the database server.
	defaultPostgresMaxIdleConns    = 10
	defaultPostgresConnMaxLifetime = 30 * time.Minute
	defaultPostgresConnMaxIdleTime = 3 * time.Minute
	// pgx caches one prepared statement per distinct SQL text and connection (default 512).
	// Dynamically built SQL (multi-row inserts, IN lists) makes that cache grow without
	// bound in practice, and every entry is memory held by the backend process.
	defaultPostgresStatementCacheCapacity = 64
)

// PostgresPoolConfig bounds the PostgreSQL connection pool. It is read once from the
// environment by LoadPostgresPoolConfig.
type PostgresPoolConfig struct {
	// MaxOpenCap is DATABASE_MAX_OPEN_CONNS. When positive it is a hard ceiling that
	// also clamps the persisted/admin pg_max_conns setting. Zero means no ceiling.
	MaxOpenCap int
	// MaxOpen is the pool size used until the persisted setting is loaded.
	MaxOpen int
	// MaxIdle is the most idle connections kept open (DATABASE_MAX_IDLE_CONNS).
	MaxIdle                int
	ConnMaxLifetime        time.Duration
	ConnMaxIdleTime        time.Duration
	StatementCacheCapacity int
	// Optional per-session settings sent as startup parameters (DATABASE_WORK_MEM,
	// DATABASE_MAX_PARALLEL_WORKERS_PER_GATHER). Both are ordinary user-level settings, so
	// they work on managed plans where the server configuration cannot be changed.
	// Empty / negative means "leave the server default".
	SessionWorkMem                     string
	SessionMaxParallelWorkersPerGather int
}

var workMemPattern = regexp.MustCompile(`^[0-9]+(kB|MB|GB)$`)

// LoadPostgresPoolConfig reads the pool settings from the environment. Invalid or
// non-positive values fall back to the safe defaults and are reported through warn.
func LoadPostgresPoolConfig(getenv func(string) string, warn func(format string, args ...any)) PostgresPoolConfig {
	if getenv == nil {
		getenv = os.Getenv
	}
	if warn == nil {
		warn = log.Printf
	}
	cfg := PostgresPoolConfig{
		MaxOpen:                defaultPostgresMaxOpenConns,
		MaxIdle:                defaultPostgresMaxIdleConns,
		ConnMaxLifetime:        defaultPostgresConnMaxLifetime,
		ConnMaxIdleTime:        defaultPostgresConnMaxIdleTime,
		StatementCacheCapacity: defaultPostgresStatementCacheCapacity,

		SessionMaxParallelWorkersPerGather: -1,
	}
	positiveInt := func(name string, dst *int) bool {
		raw := strings.TrimSpace(getenv(name))
		if raw == "" {
			return false
		}
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			warn("%s=%q is not a positive integer; using the default %d", name, raw, *dst)
			return false
		}
		*dst = n
		return true
	}
	duration := func(name string, dst *time.Duration) {
		raw := strings.TrimSpace(getenv(name))
		if raw == "" {
			return
		}
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			warn("%s=%q is not a positive duration such as 30m; using the default %s", name, raw, *dst)
			return
		}
		*dst = d
	}
	if positiveInt("DATABASE_MAX_OPEN_CONNS", &cfg.MaxOpen) {
		cfg.MaxOpenCap = cfg.MaxOpen
	}
	positiveInt("DATABASE_MAX_IDLE_CONNS", &cfg.MaxIdle)
	duration("DATABASE_CONN_MAX_LIFETIME", &cfg.ConnMaxLifetime)
	duration("DATABASE_CONN_MAX_IDLE_TIME", &cfg.ConnMaxIdleTime)
	positiveInt("DATABASE_STATEMENT_CACHE_CAPACITY", &cfg.StatementCacheCapacity)
	if raw := strings.TrimSpace(getenv("DATABASE_WORK_MEM")); raw != "" {
		if workMemPattern.MatchString(raw) {
			cfg.SessionWorkMem = raw
		} else {
			warn("DATABASE_WORK_MEM=%q is not a size such as 2MB or 512kB; leaving the server default", raw)
		}
	}
	if raw := strings.TrimSpace(getenv("DATABASE_MAX_PARALLEL_WORKERS_PER_GATHER")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= 0 && n <= 16 {
			cfg.SessionMaxParallelWorkersPerGather = n
		} else {
			warn("DATABASE_MAX_PARALLEL_WORKERS_PER_GATHER=%q is not an integer from 0 to 16; leaving the server default", raw)
		}
	}
	return cfg
}

// clampOpen applies the DATABASE_MAX_OPEN_CONNS ceiling to a requested pool size.
func (c PostgresPoolConfig) clampOpen(n int) int {
	if c.MaxOpenCap > 0 && n > c.MaxOpenCap {
		return c.MaxOpenCap
	}
	return n
}

// idleFor returns the idle limit for a pool of n open connections.
func (c PostgresPoolConfig) idleFor(n int) int {
	idle := c.MaxIdle
	if idle <= 0 {
		idle = defaultPostgresMaxIdleConns
	}
	if idle > n {
		idle = n
	}
	return idle
}

// serverConnectionShare is the part of the connections a server offers to non-superusers
// (max_connections - superuser_reserved_connections) that the pool may use when
// DATABASE_MAX_OPEN_CONNS is not set. The rest stays free for psql, migrations, a second
// instance during a rolling restart and the provider's own monitoring.
const serverConnectionShare = 70 // percent

// capForServer derives the pool ceiling from the limits the server reports. An explicit
// DATABASE_MAX_OPEN_CONNS wins but is never allowed to exceed what the server can serve.
// It returns the ceiling and a note when the explicit value had to be lowered.
func capForServer(explicit, maxConnections, reserved int) (ceiling int, lowered bool) {
	budget := maxConnections - reserved
	if budget < 1 {
		budget = 1
	}
	if explicit > 0 {
		if explicit > budget {
			return budget, true
		}
		return explicit, false
	}
	auto := budget * serverConnectionShare / 100
	if auto < 2 {
		auto = 2
	}
	if auto > budget {
		auto = budget
	}
	return auto, false
}

// adaptToServer reads max_connections and the reserved slots from the connected server and
// sets MaxOpenCap, so a small managed plan can never be driven into "too many clients" by
// the persisted pg_max_conns value. It leaves the config unchanged when the settings cannot
// be read.
func (c PostgresPoolConfig) adaptToServer(ctx context.Context, conn *sql.DB, warn func(format string, args ...any)) PostgresPoolConfig {
	var maxConnections, reserved int
	err := conn.QueryRowContext(ctx, `SELECT current_setting('max_connections')::int,
		COALESCE(NULLIF(current_setting('superuser_reserved_connections', true), '')::int, 0)
		+ COALESCE(NULLIF(current_setting('reserved_connections', true), '')::int, 0)`).Scan(&maxConnections, &reserved)
	if err != nil {
		warn("could not read the server connection limits, keeping the configured pool size: %v", err)
		return c
	}
	ceiling, lowered := capForServer(c.MaxOpenCap, maxConnections, reserved)
	if lowered {
		warn("DATABASE_MAX_OPEN_CONNS=%d exceeds the %d connections this server offers (max_connections=%d, reserved=%d); using %d",
			c.MaxOpenCap, maxConnections-reserved, maxConnections, reserved, ceiling)
	} else if c.MaxOpenCap == 0 {
		log.Printf("PostgreSQL pool ceiling %d derived from max_connections=%d (reserved=%d); set DATABASE_MAX_OPEN_CONNS to choose another", ceiling, maxConnections, reserved)
	}
	c.MaxOpenCap = ceiling
	return c
}

// openPostgresPool opens the pgx-backed pool with the statement cache bounded.
// It accepts the same DSN forms as sql.Open("pgx", dsn).
func openPostgresPool(dsn string, cfg PostgresPoolConfig) (*sql.DB, error) {
	connCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse postgres dsn: %w", err)
	}
	if cfg.StatementCacheCapacity > 0 {
		connCfg.StatementCacheCapacity = cfg.StatementCacheCapacity
	}
	// Name the sessions so pg_stat_activity shows which connections belong to the gateway.
	if _, ok := connCfg.RuntimeParams["application_name"]; !ok {
		connCfg.RuntimeParams["application_name"] = "codex2api"
	}
	if cfg.SessionWorkMem != "" {
		connCfg.RuntimeParams["work_mem"] = cfg.SessionWorkMem
	}
	if cfg.SessionMaxParallelWorkersPerGather >= 0 {
		connCfg.RuntimeParams["max_parallel_workers_per_gather"] = strconv.Itoa(cfg.SessionMaxParallelWorkersPerGather)
	}
	return stdlib.OpenDB(*connCfg), nil
}
