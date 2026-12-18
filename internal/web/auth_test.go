package web

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSessionAuthMiddleware(t *testing.T) {
	s := &Server{password: "secret123"}
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	handler := s.authMiddleware(inner)

	t.Run("allows healthz without cookie", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/healthz", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	})

	t.Run("redirects unauthenticated browser to /login", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
			t.Fatalf("got %d (%q), want 303 to /login", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("preserves chart path in login redirect", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/chart/BTC-USD", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login?next=%2Fchart%2FBTC-USD" {
			t.Fatalf("got %d (%q), want 303 to /login?next=...", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("sends HX-Redirect for unauthenticated HTMX request", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/monitors", nil)
		req.Header.Set("HX-Request", "true")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized || rec.Header().Get("HX-Redirect") != "/login" {
			t.Fatalf("got %d (%q), want 401 with HX-Redirect /login", rec.Code, rec.Header().Get("HX-Redirect"))
		}
	})

	t.Run("accepts valid session cookie", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.AddCookie(&http.Cookie{Name: sessionCookieName, Value: sessionToken("secret123")})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
	})
}

func TestChartRouteAndStaticAssets(t *testing.T) {
	yahoo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{
			"chart":{"result":[{
				"meta":{"symbol":"BTC-USD","shortName":"Bitcoin USD","currency":"USD","regularMarketPrice":50000,"regularMarketChangePercent":10.5},
				"timestamp":[1700000000,1700000300,1700000600],
				"indicators":{"quote":[{"close":[45000,null,50000]}]}
			}]}
		}`))
	}))
	defer yahoo.Close()

	srv, err := NewServer(nil, nil, nil, "secret123", slog.Default())
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.chartBaseURL = yahoo.URL
	routes := srv.Routes()
	cookie := &http.Cookie{Name: sessionCookieName, Value: sessionToken("secret123")}

	t.Run("renders full chart page when authenticated", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/chart/BTC-USD", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if !strings.Contains(body, "Bitcoin USD") || !strings.Contains(body, "/static/lightweight-charts.js") {
			t.Fatalf("unexpected chart HTML: %s", body)
		}
	})

	t.Run("renders partial on HTMX range switch", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/chart/BTC-USD?range=1mo", nil)
		req.Header.Set("HX-Request", "true")
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("got %d, want 200", rec.Code)
		}
		body := rec.Body.String()
		if strings.Contains(body, "<!doctype html>") || !strings.Contains(body, `id="chart-panel"`) {
			t.Fatalf("expected partial HTML, got: %s", body)
		}
	})

	t.Run("rejects invalid symbol", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/chart/bad$sym", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		routes.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d, want 400", rec.Code)
		}
	})

	t.Run("serves vendored JS assets", func(t *testing.T) {
		for _, path := range []string{"/static/htmx.min.js", "/static/lightweight-charts.js"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(cookie)
			rec := httptest.NewRecorder()
			routes.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
				t.Fatalf("GET %s: got %d (len=%d)", path, rec.Code, rec.Body.Len())
			}
		}
	})
}

func TestSafeNextPath(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{in: "", want: "/"},
		{in: "/", want: "/"},
		{in: "/chart/BTC-USD", want: "/chart/BTC-USD"},
		{in: "/chart/GJF.OL?range=1mo", want: "/chart/GJF.OL?range=1mo"},
		{in: "//evil.com", want: "/"},
		{in: `/\evil.com`, want: "/"},
		{in: "https://evil.com/chart/BTC-USD", want: "/"},
		{in: "/chart/bad$sym", want: "/"},
		{in: "/unknown", want: "/"},
	}

	for _, tt := range tests {
		if got := safeNextPath(tt.in); got != tt.want {
			t.Errorf("safeNextPath(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
