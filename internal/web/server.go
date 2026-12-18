package web

import (
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"webwatcher/internal/checker"
	"webwatcher/internal/monitor"
	"webwatcher/internal/notifier"
	"webwatcher/internal/scheduler"
	"webwatcher/internal/store"
)

//go:embed templates/*.html templates/partials/*.html static/*
var assetFS embed.FS

type Server struct {
	store        *store.Store
	scheduler    *scheduler.Scheduler
	notifier     notifier.Notifier
	password     string
	logger       *slog.Logger
	tmpl         *template.Template
	httpClient   *http.Client
	chartBaseURL string
}

func NewServer(st *store.Store, sched *scheduler.Scheduler, notif notifier.Notifier, password string, logger *slog.Logger) (*Server, error) {
	funcs := template.FuncMap{
		"formatTime": func(t *time.Time) string {
			if t == nil {
				return "never"
			}
			return t.Local().Format("15:04:05")
		},
		"chartPath": func(m monitor.Monitor) string {
			if m.CheckType != monitor.CheckPriceMove {
				return ""
			}
			sym := checker.YahooSymbolFromURL(m.URL)
			if sym == "" {
				return ""
			}
			return "/chart/" + url.PathEscape(sym)
		},
	}

	tmpl, err := template.New("").Funcs(funcs).ParseFS(assetFS, "templates/*.html", "templates/partials/*.html")
	if err != nil {
		return nil, fmt.Errorf("parse templates: %w", err)
	}

	return &Server{
		store:      st,
		scheduler:  sched,
		notifier:   notif,
		password:   password,
		logger:     logger,
		tmpl:       tmpl,
		httpClient: &http.Client{Timeout: 10 * time.Second},
	}, nil
}

func (s *Server) Routes() http.Handler {
	mux := http.NewServeMux()
	staticSub, _ := fs.Sub(assetFS, "static")
	staticHandler := http.StripPrefix("/static/", http.FileServer(http.FS(staticSub)))
	mux.Handle("GET /static/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		staticHandler.ServeHTTP(w, r)
	}))
	mux.HandleFunc("GET /login", s.handleLoginPage)
	mux.HandleFunc("POST /login", s.handleLoginSubmit)
	mux.HandleFunc("POST /logout", s.handleLogout)
	mux.HandleFunc("GET /{$}", s.handleIndex)
	mux.HandleFunc("GET /chart/{symbol}", s.handleChart)
	mux.HandleFunc("GET /monitors", s.handleListRows)
	mux.HandleFunc("POST /monitors", s.handleCreate)
	mux.HandleFunc("POST /monitors/{id}/check", s.handleCheckNow)
	mux.HandleFunc("POST /monitors/{id}/toggle", s.handleToggle)
	mux.HandleFunc("DELETE /monitors/{id}", s.handleDelete)
	mux.HandleFunc("POST /notify/test", s.handleTestNotify)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return s.authMiddleware(mux)
}

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	monitors, err := s.store.ListMonitors(r.Context())
	if err != nil {
		s.serverError(w, err)
		return
	}
	s.render(w, "index.html", monitors)
}

func (s *Server) handleListRows(w http.ResponseWriter, r *http.Request) {
	monitors, err := s.store.ListMonitors(r.Context())
	if err != nil {
		s.serverError(w, err)
		return
	}
	s.render(w, "monitor_rows", monitors)
}

func (s *Server) handleCreate(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	name := strings.TrimSpace(r.FormValue("name"))
	rawURL := strings.TrimSpace(r.FormValue("url"))
	checkType := monitor.CheckType(strings.TrimSpace(r.FormValue("check_type")))
	target := strings.TrimSpace(r.FormValue("target"))
	interval, _ := strconv.Atoi(r.FormValue("interval_sec"))

	parsed, err := url.ParseRequestURI(rawURL)
	if name == "" || err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		http.Error(w, "valid name and http(s) URL are required", http.StatusBadRequest)
		return
	}

	m, err := s.store.CreateMonitor(r.Context(), monitor.Monitor{
		Name:        name,
		URL:         rawURL,
		CheckType:   checkType,
		Target:      target,
		IntervalSec: interval,
	})
	if err != nil {
		s.serverError(w, err)
		return
	}

	// Run an immediate check so the user gets instant feedback.
	if checked, err := s.scheduler.CheckMonitor(r.Context(), m); err == nil {
		m = checked
	}

	s.render(w, "monitor_row", m)
}

func (s *Server) handleCheckNow(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	updated, err := s.scheduler.CheckMonitor(r.Context(), m)
	if err != nil {
		s.serverError(w, err)
		return
	}
	s.render(w, "monitor_row", updated)
}

func (s *Server) handleToggle(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	updated, err := s.store.ToggleMonitor(r.Context(), id)
	if err != nil {
		s.serverError(w, err)
		return
	}
	s.render(w, "monitor_row", updated)
}

func (s *Server) handleDelete(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return
	}
	if err := s.store.DeleteMonitor(r.Context(), id); err != nil {
		s.serverError(w, err)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *Server) handleTestNotify(w http.ResponseWriter, r *http.Request) {
	err := s.notifier.Send(r.Context(), monitor.Monitor{
		Name: "Pingu",
		URL:  "http://" + r.Host,
	}, monitor.StateOK, monitor.CheckResult{
		OK:    false,
		Value: "Toot toot! Pingu is awake and watching.",
	})
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err != nil {
		s.logger.Error("test notification failed", "err", err)
		_, _ = w.Write([]byte(`<span class="badge badge-alert">failed</span>`))
		return
	}
	_, _ = w.Write([]byte(`<span class="badge badge-ok">sent!</span>`))
}

func (s *Server) render(w http.ResponseWriter, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := s.tmpl.ExecuteTemplate(w, name, data); err != nil {
		s.serverError(w, err)
	}
}

func (s *Server) serverError(w http.ResponseWriter, err error) {
	s.logger.Error("http handler error", "err", err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}
