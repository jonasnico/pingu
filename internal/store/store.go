package store

import (
	"context"
	"database/sql"
	_ "embed"
	"fmt"
	"time"

	_ "modernc.org/sqlite"

	"webwatcher/internal/monitor"
)

//go:embed migrations/001_init.sql
var initSQL string

type Store struct {
	db *sql.DB
}

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// SQLite allows one writer at a time; a single pooled connection avoids SQLITE_BUSY.
	db.SetMaxOpenConns(1)

	if _, err := db.Exec(`PRAGMA foreign_keys = ON; PRAGMA journal_mode = WAL;`); err != nil {
		db.Close()
		return nil, fmt.Errorf("configure sqlite pragmas: %w", err)
	}
	if _, err := db.Exec(initSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("run migrations: %w", err)
	}

	return &Store{db: db}, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

// SeedDefaults inserts any default monitor that hasn't been seeded before.
// Monitors deleted by the user are remembered in seeded_defaults and won't be re-added.
func (s *Store) SeedDefaults(ctx context.Context, defaults []monitor.Monitor) error {
	for _, m := range defaults {
		seedKey := m.URL + "|" + m.Target

		var seeded int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM seeded_defaults WHERE url = ?`, seedKey).Scan(&seeded); err != nil {
			return err
		}
		if seeded > 0 {
			continue
		}

		var exists int
		if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM monitors WHERE url = ? AND target = ?`, m.URL, m.Target).Scan(&exists); err != nil {
			return err
		}
		if exists == 0 {
			if _, err := s.CreateMonitor(ctx, m); err != nil {
				return err
			}
		}

		if _, err := s.db.ExecContext(ctx, `INSERT OR IGNORE INTO seeded_defaults (url) VALUES (?)`, seedKey); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) CreateMonitor(ctx context.Context, m monitor.Monitor) (monitor.Monitor, error) {
	if m.CheckType == "" {
		m.CheckType = monitor.CheckUptime
	}
	if m.IntervalSec < 10 {
		m.IntervalSec = 60
	}
	now := time.Now().UTC()

	res, err := s.db.ExecContext(ctx, `
		INSERT INTO monitors (name, url, check_type, selector, target, interval_sec, enabled, next_check_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		m.Name, m.URL, string(m.CheckType), m.Selector, m.Target, m.IntervalSec, now, now,
	)
	if err != nil {
		return monitor.Monitor{}, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return monitor.Monitor{}, err
	}
	return s.GetMonitor(ctx, id)
}

func (s *Store) GetMonitor(ctx context.Context, id int64) (monitor.Monitor, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, url, check_type, selector, target, interval_sec, enabled,
		       last_state, last_value, last_error, last_latency_ms, last_checked_at, next_check_at, created_at
		FROM monitors WHERE id = ?`, id)
	return scanMonitor(row)
}

func (s *Store) ListMonitors(ctx context.Context) ([]monitor.Monitor, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, url, check_type, selector, target, interval_sec, enabled,
		       last_state, last_value, last_error, last_latency_ms, last_checked_at, next_check_at, created_at
		FROM monitors ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []monitor.Monitor
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) DueMonitors(ctx context.Context, now time.Time) ([]monitor.Monitor, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, url, check_type, selector, target, interval_sec, enabled,
		       last_state, last_value, last_error, last_latency_ms, last_checked_at, next_check_at, created_at
		FROM monitors
		WHERE enabled = 1 AND next_check_at <= ?
		ORDER BY next_check_at ASC`, now.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []monitor.Monitor
	for rows.Next() {
		m, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) ToggleMonitor(ctx context.Context, id int64) (monitor.Monitor, error) {
	_, err := s.db.ExecContext(ctx, `
		UPDATE monitors
		SET enabled = CASE WHEN enabled = 1 THEN 0 ELSE 1 END,
		    next_check_at = CURRENT_TIMESTAMP
		WHERE id = ?`, id)
	if err != nil {
		return monitor.Monitor{}, err
	}
	return s.GetMonitor(ctx, id)
}

func (s *Store) DeleteMonitor(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM monitors WHERE id = ?`, id)
	return err
}

func (s *Store) RecordCheck(ctx context.Context, m monitor.Monitor, res monitor.CheckResult) (monitor.Monitor, error) {
	nextState := monitor.StateAlert
	if res.OK {
		nextState = monitor.StateOK
	}
	nextValue := res.Value
	// Don't let transient fetch errors clobber the last known RSS headline or price state.
	if res.Error != "" && m.CheckType != monitor.CheckUptime {
		nextState = m.LastState
		nextValue = m.LastValue
	}
	nextCheck := res.CheckedAt.Add(time.Duration(m.IntervalSec) * time.Second).UTC()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return monitor.Monitor{}, err
	}
	defer tx.Rollback()

	_, err = tx.ExecContext(ctx, `
		INSERT INTO check_results (monitor_id, ok, status_code, latency_ms, value, error, checked_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		m.ID, boolToInt(res.OK), res.StatusCode, res.LatencyMs, res.Value, res.Error, res.CheckedAt.UTC(),
	)
	if err != nil {
		return monitor.Monitor{}, err
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE monitors
		SET last_state = ?, last_value = ?, last_error = ?, last_latency_ms = ?,
		    last_checked_at = ?, next_check_at = ?
		WHERE id = ?`,
		string(nextState), nextValue, res.Error, res.LatencyMs, res.CheckedAt.UTC(), nextCheck, m.ID,
	)
	if err != nil {
		return monitor.Monitor{}, err
	}

	if err := tx.Commit(); err != nil {
		return monitor.Monitor{}, err
	}
	return s.GetMonitor(ctx, m.ID)
}

type scanner interface {
	Scan(dest ...any) error
}

func scanMonitor(s scanner) (monitor.Monitor, error) {
	var (
		m           monitor.Monitor
		checkType   string
		lastState   string
		enabled     int
		lastChecked sql.NullTime
	)
	err := s.Scan(
		&m.ID, &m.Name, &m.URL, &checkType, &m.Selector, &m.Target, &m.IntervalSec, &enabled,
		&lastState, &m.LastValue, &m.LastError, &m.LastLatencyMs, &lastChecked, &m.NextCheckAt, &m.CreatedAt,
	)
	if err != nil {
		return monitor.Monitor{}, err
	}
	m.CheckType = monitor.CheckType(checkType)
	m.LastState = monitor.State(lastState)
	m.Enabled = enabled == 1
	if lastChecked.Valid {
		t := lastChecked.Time
		m.LastCheckedAt = &t
	}
	return m, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
