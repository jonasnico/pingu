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
	if err := ensureConfigKeyColumn(db); err != nil {
		db.Close()
		return nil, fmt.Errorf("ensure config_key column: %w", err)
	}

	return &Store{db: db}, nil
}

func ensureConfigKeyColumn(db *sql.DB) error {
	rows, err := db.Query(`PRAGMA table_info(monitors)`)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var (
			cid        int
			name, typ  string
			notNull    int
			dfltValue  sql.NullString
			primaryKey int
		)
		if err := rows.Scan(&cid, &name, &typ, &notNull, &dfltValue, &primaryKey); err != nil {
			return err
		}
		if name == "config_key" {
			return nil
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = db.Exec(`ALTER TABLE monitors ADD COLUMN config_key TEXT NOT NULL DEFAULT ''`)
	return err
}

func (s *Store) Close() error {
	return s.db.Close()
}

// SyncDefaults reconciles code-managed monitors (from defaults.go) into SQLite.
// Existing code-managed monitors are updated in place, removed defaults are deleted,
// and custom UI-created monitors (config_key = '') are left untouched.
func (s *Store) SyncDefaults(ctx context.Context, defaults []monitor.Monitor) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := time.Now().UTC()
	activeKeys := make(map[string]struct{}, len(defaults))

	for _, m := range defaults {
		if m.ConfigKey == "" {
			continue
		}
		activeKeys[m.ConfigKey] = struct{}{}
		if m.CheckType == "" {
			m.CheckType = monitor.CheckUptime
		}
		if m.IntervalSec < 10 {
			m.IntervalSec = 60
		}

		var existingID int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM monitors WHERE config_key = ?`, m.ConfigKey).Scan(&existingID)
		if err == sql.ErrNoRows {
			// Adopt a legacy default monitor from before config_key existed (only if it was seeded).
			err = tx.QueryRowContext(ctx, `
				SELECT id FROM monitors
				WHERE config_key = ''
				  AND url = ?
				  AND (target = ? OR check_type = 'price_move')
				  AND EXISTS (SELECT 1 FROM seeded_defaults WHERE url = monitors.url || '|' || monitors.target)
				LIMIT 1`, m.URL, m.Target).Scan(&existingID)
		}
		if err != nil && err != sql.ErrNoRows {
			return err
		}

		if err == nil {
			if _, err := tx.ExecContext(ctx, `
				UPDATE monitors
				SET config_key = ?, name = ?, url = ?, check_type = ?, target = ?, interval_sec = ?,
				    last_state = CASE WHEN target != ? THEN 'unknown' ELSE last_state END
				WHERE id = ?`,
				m.ConfigKey, m.Name, m.URL, string(m.CheckType), m.Target, m.IntervalSec, m.Target, existingID,
			); err != nil {
				return err
			}
			continue
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO monitors (config_key, name, url, check_type, selector, target, interval_sec, enabled, next_check_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
			m.ConfigKey, m.Name, m.URL, string(m.CheckType), m.Selector, m.Target, m.IntervalSec, now, now,
		); err != nil {
			return err
		}
	}

	rows, err := tx.QueryContext(ctx, `SELECT id, config_key FROM monitors WHERE config_key != ''`)
	if err != nil {
		return err
	}
	var staleIDs []int64
	for rows.Next() {
		var id int64
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			rows.Close()
			return err
		}
		if _, ok := activeKeys[key]; !ok {
			staleIDs = append(staleIDs, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range staleIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM monitors WHERE id = ?`, id); err != nil {
			return err
		}
	}

	return tx.Commit()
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
