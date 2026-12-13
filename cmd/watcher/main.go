package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"webwatcher/internal/checker"
	"webwatcher/internal/monitor"
	"webwatcher/internal/notifier"
	"webwatcher/internal/scheduler"
	"webwatcher/internal/store"
	"webwatcher/internal/web"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	port := envOr("PORT", "8080")
	dbPath := envOr("DB_PATH", "webwatcher.db")

	st, err := store.Open(dbPath)
	if err != nil {
		logger.Error("failed to open store", "err", err)
		os.Exit(1)
	}
	defer st.Close()

	if err := st.SeedDefaults(context.Background(), defaultMonitors()); err != nil {
		logger.Error("failed to seed default monitors", "err", err)
		os.Exit(1)
	}

	ch := checker.New(10 * time.Second)
	var notif notifier.Notifier = notifier.NewLogNotifier(logger)
	if ntfyTopic := os.Getenv("NTFY_TOPIC"); ntfyTopic != "" {
		notif = notifier.NewMultiNotifier(notif, notifier.NewNtfyNotifier(ntfyTopic))
		logger.Info("ntfy notifications enabled")
	}
	sched := scheduler.New(st, ch, notif, logger, 4, 5*time.Second)

	appPassword := os.Getenv("APP_PASSWORD")
	if appPassword != "" {
		logger.Info("session auth enabled")
	}

	webSrv, err := web.NewServer(st, sched, notif, appPassword, logger)
	if err != nil {
		logger.Error("failed to init web server", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go sched.Run(ctx)

	httpSrv := &http.Server{
		Addr:              ":" + port,
		Handler:           webSrv.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
	}()

	logger.Info("webwatcher listening", "addr", "http://localhost:"+port, "db", dbPath)
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server error", "err", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func defaultMonitors() []monitor.Monitor {
	return []monitor.Monitor{
		{
			Name:        "kode24: Nav & Gjensidige",
			URL:         "https://rss.kode24.no/",
			CheckType:   monitor.CheckRSSKeyword,
			Target:      "Nav,Gjensidige",
			IntervalSec: 300,
		},
		{
			Name:        "Bitcoin (BTC-USD) ±5%",
			URL:         "https://query1.finance.yahoo.com/v8/finance/chart/BTC-USD?interval=1d&range=1d",
			CheckType:   monitor.CheckPriceMove,
			Target:      "5",
			IntervalSec: 300,
		},
		{
			Name:        "Strategy (MSTR) ±5%",
			URL:         "https://query1.finance.yahoo.com/v8/finance/chart/MSTR?interval=1d&range=1d",
			CheckType:   monitor.CheckPriceMove,
			Target:      "5",
			IntervalSec: 300,
		},
		{
			Name:        "Nvidia (NVDA) ±5%",
			URL:         "https://query1.finance.yahoo.com/v8/finance/chart/NVDA?interval=1d&range=1d",
			CheckType:   monitor.CheckPriceMove,
			Target:      "5",
			IntervalSec: 300,
		},
	}
}
