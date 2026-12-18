<p align="center">
  <img src="docs/pingu.svg" width="540" alt="Pingu – Toot toot! Web watcher" />
</p>

Pingu watches stuff so you don't have to, then **pings u** on [ntfy](https://ntfy.sh) when something actually matters.

- **Uptime** – honks if a URL stops returning `2xx`.
- **RSS keywords** – catches whole-word hits and drops the article link in the alert.
- **Price moves** – ignores the noise, only yells on big ±% pumps/dumps, and links to a built-in `/chart/{symbol}` page.

```bash
PUBLIC_URL=http://localhost:8080 APP_PASSWORD=secret NTFY_TOPIC=your-topic go run ./cmd/watcher
```

Default watches live in `cmd/watcher/defaults.go` and sync automatically on startup. Anything you add in the UI stays untouched.

Env vars: `PORT` (`8080`), `DB_PATH` (`webwatcher.db`), `APP_PASSWORD`, `NTFY_TOPIC`, `PUBLIC_URL`.
