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
		name   string
		body   string
		target string
		wantOK bool
	}{
		{
			name:   "small move is ok",
			body:   `{"chart":{"result":[{"meta":{"currency":"USD","regularMarketPrice":127.53,"regularMarketChangePercent":1.56}}]}}`,
			target: "5",
			wantOK: true,
		},
		{
			name:   "big drop triggers alert",
			body:   `{"chart":{"result":[{"meta":{"currency":"USD","regularMarketPrice":60.16,"regularMarketChangePercent":-6.48}}]}}`,
			target: "5",
			wantOK: false,
		},
		{
			name:   "big surge triggers alert",
			body:   `{"chart":{"result":[{"meta":{"currency":"USD","regularMarketPrice":55000.0,"regularMarketChangePercent":8.2}}]}}`,
			target: "5",
			wantOK: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = w.Write([]byte(tt.body))
			}))
			defer srv.Close()

			c := New(2 * time.Second)
			res := c.Check(context.Background(), monitor.Monitor{
				URL:       srv.URL,
				CheckType: monitor.CheckPriceMove,
				Target:    tt.target,
			})
			if res.OK != tt.wantOK {
				t.Fatalf("got OK=%v, want %v (value=%q, err=%q)", res.OK, tt.wantOK, res.Value, res.Error)
			}
		})
	}
}
