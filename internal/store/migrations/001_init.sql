CREATE TABLE IF NOT EXISTS monitors (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    config_key      TEXT NOT NULL DEFAULT '',
    name            TEXT NOT NULL,
    url             TEXT NOT NULL,
    check_type      TEXT NOT NULL DEFAULT 'uptime',
    selector        TEXT NOT NULL DEFAULT '',
    target          TEXT NOT NULL DEFAULT '',
    interval_sec    INTEGER NOT NULL DEFAULT 60,
    enabled         INTEGER NOT NULL DEFAULT 1,
    last_state      TEXT NOT NULL DEFAULT 'unknown',
    last_value      TEXT NOT NULL DEFAULT '',
    last_error      TEXT NOT NULL DEFAULT '',
    last_latency_ms INTEGER NOT NULL DEFAULT 0,
    last_checked_at DATETIME,
    next_check_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at      DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS check_results (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    monitor_id  INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    ok          INTEGER NOT NULL,
    status_code INTEGER NOT NULL DEFAULT 0,
    latency_ms  INTEGER NOT NULL DEFAULT 0,
    value       TEXT NOT NULL DEFAULT '',
    error       TEXT NOT NULL DEFAULT '',
    checked_at  DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_monitors_due ON monitors(enabled, next_check_at);
CREATE INDEX IF NOT EXISTS idx_results_monitor ON check_results(monitor_id, checked_at DESC);

CREATE TABLE IF NOT EXISTS seeded_defaults (
    url TEXT PRIMARY KEY
);
