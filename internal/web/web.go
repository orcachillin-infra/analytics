// Package web is the server-rendered ui for analytics: an overview
// dashboard with a timeseries chart and grouped tables, plus a recent
// requests listing. Styling comes from max's shared css library
// (vendored under static/shared.css); htmx does the interactive bits.
// No client-side rendering framework.
package web

import (
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"git.orcachill.in/max/analytics/internal/store"
)

//go:embed templates/*.html static/*
var webFS embed.FS

// DefaultTheme is used when the visitor hasn't picked a theme yet.
const DefaultTheme = "ocean"

// Server serves the web ui.
type Server struct {
	store  *store.Store
	log    *slog.Logger
	themes []string
	pages  map[string]*template.Template
	mux    *http.ServeMux
}

func New(st *store.Store, log *slog.Logger) (*Server, error) {
	s := &Server{store: st, log: log, pages: map[string]*template.Template{}, mux: http.NewServeMux()}

	if raw, err := webFS.ReadFile("static/themes.txt"); err == nil {
		s.themes = strings.Fields(string(raw))
	}
	if len(s.themes) == 0 {
		s.themes = []string{"dark", "ocean", "light"}
	}

	funcs := template.FuncMap{
		"date": func(t time.Time) string {
			if t.IsZero() {
				return "—"
			}
			return t.UTC().Format("2006-01-02")
		},
		"datetime": func(t time.Time) string {
			return t.UTC().Format("2006-01-02 15:04 UTC")
		},
		"shortTime": func(t time.Time) string { return t.UTC().Format("15:04") },
		"chart": func(c Chart) template.HTML {
			return template.HTML(c.Render()) // server-generated svg only
		},
		"pct":        func(v float64) string { return fmt.Sprintf("%.2f%%", v*100) },
		"ms":         func(v float64) string { return fmt.Sprintf("%.1fms", v) },
		"msInt":      func(v int64) string { return fmt.Sprintf("%dms", v) },
		"human":      humanCount,
		"humanBytes": humanBytes,
		"inc":        func(n int) int { return n + 1 },
		"dec":        func(n int) int { return n - 1 },
		"statusBadge": func(status any) string {
			var n int
			switch v := status.(type) {
			case int:
				n = v
			case string:
				n, _ = strconv.Atoi(v)
			}
			switch {
			case n >= 500:
				return "badge-danger"
			case n >= 400:
				return "badge-warning"
			case n >= 200 && n < 400:
				return "badge-success"
			default:
				return ""
			}
		},
		"maxCount": func(rows []store.CountName) int64 {
			var m int64
			for _, r := range rows {
				if r.Count > m {
					m = r.Count
				}
			}
			return m
		},
		"barWidth": func(count, max int64) int {
			if max <= 0 {
				return 0
			}
			n := int(count * 100 / max)
			if n < 1 {
				return 1
			}
			return n
		},
	}

	pages := []string{"home.html", "requests.html", "error.html"}
	for _, name := range pages {
		t, err := template.New("layout.html").Funcs(funcs).ParseFS(webFS,
			"templates/layout.html", "templates/"+name)
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", name, err)
		}
		s.pages[name] = t
	}

	s.routes()
	return s, nil
}

// Handler returns the http handler for the ui.
func (s *Server) Handler() http.Handler { return s.mux }

func (s *Server) routes() {
	staticFS, err := fs.Sub(webFS, "static")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /_/", http.StripPrefix("/_/", http.FileServerFS(staticFS)))

	s.mux.HandleFunc("/", s.handleDashboard)
	s.mux.HandleFunc("GET /requests", s.handleRequests)
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	s.mux.HandleFunc("/__analytics/collect", s.handleCollect)
}

// baseData is embedded in every page's template data.
type baseData struct {
	Title        string
	Nav          string
	Themes       []string
	DefaultTheme string
}

func (s *Server) base(title, nav string) baseData {
	return baseData{
		Title:        title,
		Nav:          nav,
		Themes:       s.themes,
		DefaultTheme: DefaultTheme,
	}
}

// render executes the layout + page template into a buffer first so a
// template error doesn't leave a half-written page.
func (s *Server) render(w http.ResponseWriter, page string, status int, data any) {
	t, ok := s.pages[page]
	if !ok {
		http.Error(w, "unknown page template", http.StatusInternalServerError)
		return
	}
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "layout.html", data); err != nil {
		s.log.Error("render page", "page", page, "err", err)
		http.Error(w, "template error: "+err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = buf.WriteTo(w)
}

type errorData struct {
	baseData
	Code    int
	Message string
}

func (s *Server) renderError(w http.ResponseWriter, r *http.Request, code int, msg string) {
	s.render(w, "error.html", code, errorData{
		baseData: s.base(fmt.Sprintf("error %d", code), ""),
		Code:     code,
		Message:  msg,
	})
}

func humanCount(n int64) string {
	switch {
	case n >= 1000000:
		return fmt.Sprintf("%.1fm", float64(n)/1000000)
	case n >= 1000:
		return fmt.Sprintf("%.1fk", float64(n)/1000)
	default:
		return strconv.FormatInt(n, 10)
	}
}

func humanBytes(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/float64(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/float64(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
