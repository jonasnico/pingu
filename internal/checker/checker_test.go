package checker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"webwatcher/internal/monitor"
)

func TestCheckUptime(t *testing.T) {
	tests := []struct {
		name       string
		statusCode int
		wantOK     bool
	}{
		{name: "200 is ok", statusCode: http.StatusOK, wantOK: true},
		{name: "503 is alert", statusCode: http.StatusServiceUnavailable, wantOK: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.statusCode)
			}))
			defer srv.Close()

			c := New(2 * time.Second)
			res := c.Check(context.Background(), monitor.Monitor{
				ID:        1,
				Name:      "test",
				URL:       srv.URL,
				CheckType: monitor.CheckUptime,
			})

			if res.OK != tt.wantOK {
				t.Fatalf("got OK=%v, want %v (err=%q)", res.OK, tt.wantOK, res.Error)
			}
			if res.StatusCode != tt.statusCode {
				t.Fatalf("got status=%d, want %d", res.StatusCode, tt.statusCode)
			}
		})
	}
}

func TestCheckRSSKeyword(t *testing.T) {
	feed := `<?xml version="1.0" encoding="utf-8"?>
<rss version="2.0"><channel>
  <item><title>Ny navigasjon i nettleseren</title><description>Ingen match her</description></item>
  <item><title>Gjensidige satser på Go</title><link>https://www.kode24.no/artikkel/123</link><description>Utviklere på Ellingsrudåsen forteller</description></item>
</channel></rss>`

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(feed))
	}))
	defer srv.Close()

	c := New(2 * time.Second)

	t.Run("matches whole word keyword", func(t *testing.T) {
		res := c.Check(context.Background(), monitor.Monitor{
			URL:       srv.URL,
			CheckType: monitor.CheckRSSKeyword,
			Target:    "Nav,Gjensidige",
		})
		if res.OK {
			t.Fatalf("expected alert (OK=false) on keyword match, got value=%q", res.Value)
		}
		if res.Link != "https://www.kode24.no/artikkel/123" {
			t.Fatalf("got link=%q, want article URL", res.Link)
		}
	})

	t.Run("matches norwegian unicode keyword", func(t *testing.T) {
		res := c.Check(context.Background(), monitor.Monitor{
			URL:       srv.URL,
			CheckType: monitor.CheckRSSKeyword,
			Target:    "Ellingsrudåsen",
		})
		if res.OK {
			t.Fatalf("expected alert (OK=false) on Norwegian keyword match, got value=%q", res.Value)
		}
	})

	t.Run("ignores partial word like navigasjon", func(t *testing.T) {
		res := c.Check(context.Background(), monitor.Monitor{
			URL:       srv.URL,
			CheckType: monitor.CheckRSSKeyword,
			Target:    "Nav",
		})
		if !res.OK {
			t.Fatalf("expected OK=true when only partial word appears, got value=%q", res.Value)
		}
	})
}

func TestCheckPriceMove(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		target    string
		lastState monitor.State
		publicURL string
		wantOK    bool
		wantLink  string
	}{
		{
			name:      "move under 10% is ok",
			body:      `{"chart":{"result":[{"meta":{"symbol":"BTC-USD","currency":"USD","regularMarketPrice":45990.24,"regularMarketChangePercent":5.08}}]}}`,
			target:    "10",
			lastState: monitor.StateOK,
			publicURL: "https://pingu.example.com",
			wantOK:    true,
			wantLink:  "https://pingu.example.com/chart/BTC-USD",
		},
		{
			name:      "big drop triggers alert",
			body:      `{"chart":{"result":[{"meta":{"symbol":"MSTR","currency":"USD","regularMarketPrice":60.16,"regularMarketChangePercent":-11.48}}]}}`,
			target:    "10",
			lastState: monitor.StateOK,
			publicURL: "https://pingu.example.com",
			wantOK:    false,
			wantLink:  "https://pingu.example.com/chart/MSTR",
		},
		{
			name:      "big surge triggers alert",
			body:      `{"chart":{"result":[{"meta":{"symbol":"BTC-USD","currency":"USD","regularMarketPrice":55000.0,"regularMarketChangePercent":12.2}}]}}`,
			target:    "10",
			lastState: monitor.StateOK,
			wantOK:    false,
			wantLink:  "https://finance.yahoo.com/quote/BTC-USD/",
		},
		{
			name:      "hysteresis keeps alert active while hovering near threshold",
			body:      `{"chart":{"result":[{"meta":{"symbol":"BTC-USD","currency":"USD","regularMarketPrice":50000.0,"regularMarketChangePercent":9.2}}]}}`,
			target:    "10",
			lastState: monitor.StateAlert,
			wantOK:    false,
			wantLink:  "https://finance.yahoo.com/quote/BTC-USD/",
		},
		{
			name:      "hysteresis clears alert once move drops below re-arm band",
			body:      `{"chart":{"result":[{"meta":{"symbol":"BTC-USD","currency":"USD","regularMarketPrice":48000.0,"regularMarketChangePercent":7.5}}]}}`,
			target:    "10",
			lastState: monitor.StateAlert,
			wantOK:    true,
			wantLink:  "https://finance.yahoo.com/quote/BTC-USD/",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			c := New(2 * time.Second).WithPublicURL(tt.publicURL)
			res := c.Check(context.Background(), monitor.Monitor{
				URL:       srv.URL,
				CheckType: monitor.CheckPriceMove,
				Target:    tt.target,
				LastState: tt.lastState,
			})
			if res.OK != tt.wantOK {
				t.Fatalf("got OK=%v, want %v (value=%q, err=%q)", res.OK, tt.wantOK, res.Value, res.Error)
			}
			if res.Link != tt.wantLink {
				t.Fatalf("got link=%q, want %q", res.Link, tt.wantLink)
			}
		})
	}
}

func TestYahooSymbolFromURL(t *testing.T) {
	got := YahooSymbolFromURL("https://query1.finance.yahoo.com/v8/finance/chart/GJF.OL?interval=1d&range=1d")
	if got != "GJF.OL" {
		t.Fatalf("got %q, want GJF.OL", got)
	}
	if sym := YahooSymbolFromURL("https://example.com/rss"); sym != "" {
		t.Fatalf("got %q, want empty", sym)
	}
}
