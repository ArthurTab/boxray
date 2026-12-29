// Package ui serves the page that shows results of boxray, and lets it scan the
// machines that the user saved. The page is built from frontend/.
package ui

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync/atomic"
	"time"

	"github.com/ArthurTab/boxray/frontend"
	"github.com/ArthurTab/boxray/internal/store"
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

// Options is what the page can show and do.
type Options struct {
	Token string // keeps out the other users of this machine, who can reach the port too
	Scan  []byte // a result to show first; may be empty
	Store *store.Store
	// Run scans a machine and saves the result, until ctx ends. An empty host is
	// the one saved under that name. It writes what a person should read to stderr.
	Run func(ctx context.Context, name, host string, sudo bool, stderr io.Writer) error
}

// Server serves the page at /<token>/, and what it needs at /<token>/api/v1/.
type Server struct {
	Options
	handler http.Handler
	scans   scans
	code    string
	opened  atomic.Bool // or nobody needs to any more
	started time.Time
}

// New returns a server whose scans stop with ctx. Wait for them with Wait.
func New(ctx context.Context, o Options) *Server {
	s := &Server{Options: o, code: rand.Text(), started: time.Now(), scans: scans{ctx: ctx, byName: map[string]*scan{}}}
	root := "/" + o.Token + "/"
	api := root + "api/v1/"
	mux := http.NewServeMux()
	mux.HandleFunc("GET /open/{code}", s.open)
	mux.HandleFunc("GET "+root+"{$}", func(w http.ResponseWriter, _ *http.Request) {
		s.opened.Store(true)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(frontend.Page)
	})
	mux.HandleFunc("GET "+api+"scan", func(w http.ResponseWriter, _ *http.Request) {
		if len(o.Scan) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeScan(w, o.Scan)
	})
	mux.HandleFunc("GET "+api+"machines", s.listMachines)
	mux.HandleFunc("DELETE "+api+"machines/{name}", s.removeMachine)
	mux.HandleFunc("GET "+api+"machines/{name}/scans/{id}", s.readScan)
	mux.HandleFunc("GET "+api+"machines/{name}/scans/{id}/since/{old}", s.compareScans)
	mux.HandleFunc("POST "+api+"machines/{name}/scans", s.importScan)
	mux.HandleFunc("PUT "+api+"machines/{name}/running", s.startScan)
	mux.HandleFunc("DELETE "+api+"machines/{name}/running", s.stopScan)
	// A website cannot know the token. If it leaks, this still keeps the website
	// from starting anything.
	s.handler = http.NewCrossOriginProtection().Handler(mux)
	return s
}

// openWithin is how long a browser has to start.
const openWithin = 30 * time.Second

// OpenPath leads to the page once. The command that opens a browser is visible to
// the other users of the machine, and the token must not be.
func (s *Server) OpenPath() string { return "/open/" + s.code }

func (s *Server) open(w http.ResponseWriter, r *http.Request) {
	if r.PathValue("code") != s.code || time.Since(s.started) > openWithin || !s.opened.CompareAndSwap(false, true) {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, "/"+s.Token+"/", http.StatusSeeOther)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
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
	s.handler.ServeHTTP(w, r)
}

func portOf(host string) string {
	if _, port, err := net.SplitHostPort(host); err == nil {
		return ":" + port
	}
	return ""
}
