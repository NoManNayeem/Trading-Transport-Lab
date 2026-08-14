// Package store persists experiment results to SQLite so runs can be listed and
// compared later without re-reading JSON artifacts (PRD §20). Uses the pure-Go
// modernc.org/sqlite driver (no CGO), so it works everywhere the binaries do.
package store

import (
	"database/sql"
	"fmt"

	_ "modernc.org/sqlite"

	"github.com/tradingtransportlab/ttl/services/metrics"
)

// DB wraps a SQLite connection and the result schema.
type DB struct{ sql *sql.DB }

const schema = `
CREATE TABLE IF NOT EXISTS runs (
  run_id        INTEGER PRIMARY KEY AUTOINCREMENT,
  experiment_id TEXT NOT NULL,
  transport     TEXT NOT NULL,
  profile       TEXT,
  clock_sync    TEXT,
  client_kind   TEXT,
  duration_sec  REAL,
  received      INTEGER,
  missing       INTEGER,
  duplicate     INTEGER,
  reordered     INTEGER,
  loss_percent  REAL,
  msgs_per_sec  REAL,
  p50_ns        INTEGER,
  p95_ns        INTEGER,
  p99_ns        INTEGER,
  p999_ns       INTEGER,
  max_ns        INTEGER,
  created_at    TEXT DEFAULT (datetime('now'))
);
CREATE TABLE IF NOT EXISTS streams (
  run_id        INTEGER NOT NULL REFERENCES runs(run_id) ON DELETE CASCADE,
  type          TEXT, channel TEXT,
  sent          INTEGER, received INTEGER, missing INTEGER,
  duplicate     INTEGER, reordered INTEGER, loss_percent REAL,
  msgs_per_sec  REAL, p50_ns INTEGER, p99_ns INTEGER, p999_ns INTEGER
);
CREATE INDEX IF NOT EXISTS idx_runs_exp ON runs(experiment_id);
`

// Open opens (creating if needed) the SQLite database and applies the schema.
func Open(path string) (*DB, error) {
	sqldb, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err := sqldb.Exec(schema); err != nil {
		sqldb.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return &DB{sql: sqldb}, nil
}

func (d *DB) Close() error { return d.sql.Close() }

// Save inserts one run (and its per-stream rows) and returns the run_id.
func (d *DB) Save(res metrics.Result) (int64, error) {
	tx, err := d.sql.Begin()
	if err != nil {
		return 0, err
	}
	o := res.Overall
	r, err := tx.Exec(
		`INSERT INTO runs (experiment_id,transport,profile,clock_sync,client_kind,duration_sec,
		 received,missing,duplicate,reordered,loss_percent,msgs_per_sec,p50_ns,p95_ns,p99_ns,p999_ns,max_ns)
		 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		res.ExperimentID, res.Transport, res.Profile, res.ClockSync, res.ClientKind, res.DurationSec,
		o.Received, o.Missing, o.Duplicate, o.Reordered, o.LossPercent, o.MsgsPerSec,
		o.Latency.P50Ns, o.Latency.P95Ns, o.Latency.P99Ns, o.Latency.P999Ns, o.Latency.MaxNs,
	)
	if err != nil {
		tx.Rollback()
		return 0, err
	}
	runID, _ := r.LastInsertId()
	for _, s := range res.Streams {
		if _, err := tx.Exec(
			`INSERT INTO streams (run_id,type,channel,sent,received,missing,duplicate,reordered,loss_percent,msgs_per_sec,p50_ns,p99_ns,p999_ns)
			 VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			runID, s.Type, s.Channel, s.Sent, s.Received, s.Missing, s.Duplicate, s.Reordered,
			s.LossPercent, s.MsgsPerSec, s.Latency.P50Ns, s.Latency.P99Ns, s.Latency.P999Ns,
		); err != nil {
			tx.Rollback()
			return 0, err
		}
	}
	return runID, tx.Commit()
}

// RunSummary is a row from the runs table for listing/compare.
type RunSummary struct {
	RunID        int64
	ExperimentID string
	Transport    string
	Profile      string
	ClockSync    string
	DurationSec  float64
	Received     uint64
	LossPercent  float64
	MsgsPerSec   float64
	P50Ns        int64
	P95Ns        int64
	P99Ns        int64
	P999Ns       int64
	CreatedAt    string
}

// List returns the most recent runs (newest first), up to limit.
func (d *DB) List(limit int) ([]RunSummary, error) {
	rows, err := d.sql.Query(
		`SELECT run_id,experiment_id,transport,profile,clock_sync,duration_sec,received,loss_percent,
		 msgs_per_sec,p50_ns,p95_ns,p99_ns,p999_ns,created_at
		 FROM runs ORDER BY run_id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RunSummary
	for rows.Next() {
		var s RunSummary
		if err := rows.Scan(&s.RunID, &s.ExperimentID, &s.Transport, &s.Profile, &s.ClockSync,
			&s.DurationSec, &s.Received, &s.LossPercent, &s.MsgsPerSec,
			&s.P50Ns, &s.P95Ns, &s.P99Ns, &s.P999Ns, &s.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
