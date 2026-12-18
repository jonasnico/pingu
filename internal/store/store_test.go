package store

import (
	"context"
	"path/filepath"
	"testing"

	"webwatcher/internal/monitor"
)

func TestSyncDefaults(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	const (
		btcURL  = "https://query1.finance.yahoo.com/v8/finance/chart/BTC-USD?interval=1d&range=1d"
		nvdaURL = "https://query1.finance.yahoo.com/v8/finance/chart/NVDA?interval=1d&range=1d"
		ethURL  = "https://query1.finance.yahoo.com/v8/finance/chart/ETH-USD?interval=1d&range=1d"
	)

	// Simulate a legacy seeded BTC-USD monitor (config_key='' + entry in seeded_defaults).
	legacyBTC, err := st.CreateMonitor(ctx, monitor.Monitor{
		Name:        "Bitcoin (BTC-USD) ±5%",
		URL:         btcURL,
		CheckType:   monitor.CheckPriceMove,
		Target:      "5",
		IntervalSec: 300,
	})
	if err != nil {
		t.Fatalf("CreateMonitor legacy btc: %v", err)
	}
	if _, err := st.db.ExecContext(ctx, `INSERT INTO seeded_defaults (url) VALUES (?)`, btcURL+"|5"); err != nil {
		t.Fatalf("insert seeded_defaults: %v", err)
	}

	// User creates a custom monitor in the UI (not in seeded_defaults, config_key='').
	custom, err := st.CreateMonitor(ctx, monitor.Monitor{
		Name:        "Custom ETH ±2%",
		URL:         ethURL,
		CheckType:   monitor.CheckPriceMove,
		Target:      "2",
		IntervalSec: 300,
	})
	if err != nil {
		t.Fatalf("CreateMonitor custom: %v", err)
	}

	// First sync: adopts legacy BTC-USD (updating to ±10%), adds NVDA, leaves custom ETH untouched.
	if err := st.SyncDefaults(ctx, []monitor.Monitor{
		{ConfigKey: "price-btc", Name: "Bitcoin (BTC-USD) ±10%", URL: btcURL, CheckType: monitor.CheckPriceMove, Target: "10", IntervalSec: 300},
		{ConfigKey: "price-nvda", Name: "Nvidia (NVDA) ±10%", URL: nvdaURL, CheckType: monitor.CheckPriceMove, Target: "10", IntervalSec: 300},
	}); err != nil {
		t.Fatalf("SyncDefaults 1: %v", err)
	}

	gotBTC, err := st.GetMonitor(ctx, legacyBTC.ID)
	if err != nil {
		t.Fatalf("GetMonitor btc: %v", err)
	}
	if gotBTC.Target != "10" || gotBTC.Name != "Bitcoin (BTC-USD) ±10%" {
		t.Fatalf("got btc target=%q name=%q, want 10 and ±10%%", gotBTC.Target, gotBTC.Name)
	}

	gotCustom, err := st.GetMonitor(ctx, custom.ID)
	if err != nil {
		t.Fatalf("GetMonitor custom: %v", err)
	}
	if gotCustom.Target != "2" {
		t.Fatalf("custom watch was modified: got %q, want 2", gotCustom.Target)
	}

	// Second sync: remove NVDA from defaults.go -> NVDA is deleted, custom ETH stays.
	if err := st.SyncDefaults(ctx, []monitor.Monitor{
		{ConfigKey: "price-btc", Name: "Bitcoin (BTC-USD) ±12%", URL: btcURL, CheckType: monitor.CheckPriceMove, Target: "12", IntervalSec: 300},
	}); err != nil {
		t.Fatalf("SyncDefaults 2: %v", err)
	}

	all, err := st.ListMonitors(ctx)
	if err != nil {
		t.Fatalf("ListMonitors: %v", err)
	}
	if len(all) != 2 {
		t.Fatalf("got %d monitors, want 2 (btc + custom eth)", len(all))
	}
	for _, m := range all {
		if m.URL == nvdaURL {
			t.Fatalf("removed default NVDA should have been deleted")
		}
		if m.ID == legacyBTC.ID && m.Target != "12" {
			t.Fatalf("btc threshold should have updated to 12, got %q", m.Target)
		}
		if m.ID == custom.ID && m.Target != "2" {
			t.Fatalf("custom watch should remain 2, got %q", m.Target)
		}
	}
}
