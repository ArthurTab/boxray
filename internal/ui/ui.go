// Package ui serves the page that shows a result of boxray. The page is built
// from frontend/ and only knows the public JSON format.
package ui

import (
	"crypto/sha256"
	"encoding/base64"
	"net"
	"net/http"
	"regexp"
	"strings"

	"github.com/ArthurTab/boxray/frontend"
)

var inline = regexp.MustCompile(`(?s)<(script|style)[^>]*>(.*?)</(?:script|style)>`)

// policy only lets the code of the page run, and only lets it talk to boxray: a
// scan describes a whole machine, and holds text that others chose.
var policy = func() string {
	sources := map[string]string{}
	for _, m := range inline.FindAllSubmatch(frontend.Page, -1) {
		sum := sha256.Sum256(m[2])
		sources[string(m[1])] += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
	}
	return "default-src 'none'; script-src" + sources["script"] + "; style-src" + sources["style"] +
		"; font-src data:; img-src data:; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
}()

// Handler serves the page at /token/ and scan at /token/api/v1/scan. An empty scan makes the
// page ask for a file. The token keeps out the other users of this machine, who
// can reach the port too.
func Handler(token string, scan []byte) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /"+token+"/{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(frontend.Page)
	})
	mux.HandleFunc("GET /"+token+"/api/v1/scan", func(w http.ResponseWriter, _ *http.Request) {
		if len(scan) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(scan)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Any port, for those who forward one over SSH. Another name is a site that
		// made its own domain lead here.
		if name := strings.TrimSuffix(r.Host, portOf(r.Host)); name != "127.0.0.1" && name != "localhost" {
			http.Error(w, "unknown host", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", policy)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cross-Origin-Resource-Policy", "same-origin")
		h.Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

func portOf(host string) string {
	if _, port, err := net.SplitHostPort(host); err == nil {
		return ":" + port
	}
	return ""
}
