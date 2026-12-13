package web

import (
	"net/http"
	"net/http/httptest"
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
