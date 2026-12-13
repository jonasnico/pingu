# WebWatcher

A lightweight Go + HTMX + SQLite web monitor.

## Run locally

```bash
go run ./cmd/watcher
```

Open http://localhost:8080.

## Run tests

```bash
go test ./...
```

## Next things to build
1. **More check types** (`internal/checker`): add `contains` (body substring) and `selector` (CSS extraction with `goquery` + price threshold).
2. **Real alerts** (`internal/notifier`): implement `NtfyNotifier` (`https://ntfy.sh/<topic>`) or a Discord webhook notifier.
3. **History view** (`internal/store` + `internal/web`): query recent `check_results` and render them per monitor.
4. **Simple auth** (`internal/web`): add middleware checking `APP_PASSWORD` before deploying publicly.
5. **Deploy**: run on Fly.io or Railway with a persistent volume mounted at `/data`.
