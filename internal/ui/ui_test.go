package ui

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/frontend"
	"github.com/ArthurTab/boxray/internal/store"
)

func TestHandler(t *testing.T) {
	h := New(t.Context(), Options{Token: "token", Scan: []byte(`{"a":1}`), Store: store.At(t.TempDir())})
	for _, tt := range []struct {
		method, host, path string
		status             int
		body               string
	}{
		{"GET", "127.0.0.1:4000", "/token/", 200, `<div id="app">`},
		{"GET", "localhost:8080", "/token/api/v1/scan", 200, `{"a":1}`},
		{"GET", "localhost", "/token/api/v1/scan", 200, `{"a":1}`},
		{"GET", "127.0.0.1:4000", "/", 404, ""},
		{"GET", "127.0.0.1:4000", "/api/v1/scan", 404, ""},
		{"GET", "127.0.0.1:4000", "/other/api/v1/scan", 404, ""},
		{"POST", "127.0.0.1:4000", "/token/api/v1/scan", 405, ""},
		{"GET", "evil.example.com:4000", "/token/api/v1/scan", 403, ""},
		{"GET", "127.0.0.1.example.com", "/token/api/v1/scan", 403, ""},
	} {
		r := httptest.NewRequest(tt.method, tt.path, nil)
		r.Host = tt.host
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tt.status || !strings.Contains(w.Body.String(), tt.body) {
			t.Errorf("%s %s%s: got %d", tt.method, tt.host, tt.path, w.Code)
		}
	}
	r := httptest.NewRequest("GET", "/token/api/v1/scan", nil)
	r.Host = "localhost"
	w := httptest.NewRecorder()
	New(t.Context(), Options{Token: "token"}).ServeHTTP(w, r)
	if w.Code != 204 {
		t.Errorf("without a scan: got %d", w.Code)
	}
}

func TestPolicy(t *testing.T) {
	if strings.Contains(policy, "unsafe") || strings.Count(policy, "'sha256-") < 2 {
		t.Error(policy)
	}
	// The policy would block them, and nobody would see why the page is broken.
	for _, s := range []string{`src="http`, `href="http`, `src="/`, `href="/`} {
		if strings.Contains(string(frontend.Page), s) {
			t.Errorf("the page loads something from outside: %s", s)
		}
	}
}
