package web

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestTemplatesParse builds the server with a nil store: template parsing
// happens in New, and the error page renders without touching the db.
func TestTemplatesParse(t *testing.T) {
	s, err := New(nil, slog.Default())
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", "/nope", nil)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status: %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "404") || !strings.Contains(rec.Body.String(), "analytics") {
		t.Errorf("error page body missing expected content: %s", rec.Body.String()[:200])
	}
	// static assets are embedded
	req = httptest.NewRequest("GET", "/_/shared.css", nil)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ".card") {
		t.Errorf("shared.css: %d", rec.Code)
	}
	req = httptest.NewRequest("GET", "/_/themes.txt", nil)
	rec = httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ocean") {
		t.Errorf("themes.txt: %d", rec.Code)
	}
}
