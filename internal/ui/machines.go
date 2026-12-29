package ui

import (
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/ArthurTab/boxray/internal/diff"
	"github.com/ArthurTab/boxray/internal/report"
	"github.com/ArthurTab/boxray/internal/store"
)

// machine is one line of the list: what is saved, and what is going on.
type machine struct {
	Name    string      `json:"name"`
	Host    string      `json:"host,omitempty"`
	Local   bool        `json:"local,omitempty"`
	Sudo    bool        `json:"sudo,omitempty"`
	Saved   bool        `json:"saved"` // false until a first scan succeeds
	Scans   []savedScan `json:"scans"` // the latest first
	Running bool        `json:"running"`
	Failure string      `json:"failure,omitempty"` // what the last scan said, if it failed
}

type savedScan struct {
	ID        string    `json:"id"`
	StartedAt time.Time `json:"started_at"`
}

func (s *Server) listMachines(w http.ResponseWriter, _ *http.Request) {
	// Before the files: a scan that ends in between still shows as running, and not
	// as a machine that is gone.
	scans := s.scans.list()
	saved, err := s.Store.Machines()
	if err != nil {
		fail(w, err)
		return
	}
	list := []machine{}
	for _, m := range saved {
		times, err := s.Store.Scans(m.Name)
		if errors.Is(err, fs.ErrNotExist) {
			continue // removed in the meantime
		}
		if err != nil {
			fail(w, err)
			return
		}
		line := machine{Name: m.Name, Host: m.Host, Local: m.Local, Sudo: m.Sudo, Saved: true, Scans: []savedScan{}}
		for _, at := range times {
			line.Scans = append(line.Scans, savedScan{store.ID(at), at})
		}
		if scan, ok := scans[m.Name]; ok {
			line.Running, line.Failure = scan.Running, scan.Failure
			if line.Host == "" && !line.Local { // imported: this is the address that was tried
				line.Host, line.Sudo = scan.Host, scan.Sudo
			}
			delete(scans, m.Name)
		}
		list = append(list, line)
	}
	for _, scan := range scans {
		list = append(list, scan)
	}
	slices.SortFunc(list, func(a, b machine) int { return strings.Compare(a.Name, b.Name) })
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) removeMachine(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if s.scans.running(name) {
		refuse(w, http.StatusConflict, "scan_running", "a scan is running")
		return
	}
	s.scans.stop(name)
	if err := s.Store.Remove(name); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) readScan(w http.ResponseWriter, r *http.Request) {
	at, err := store.ParseID(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	data, err := s.Store.ReadScan(r.PathValue("name"), at)
	if err != nil {
		fail(w, err)
		return
	}
	writeScan(w, data)
}

// compareScans tells what changed between two scans of a machine.
func (s *Server) compareScans(w http.ResponseWriter, r *http.Request) {
	var reports [2]report.Report
	for i, id := range []string{r.PathValue("old"), r.PathValue("id")} {
		at, err := store.ParseID(id)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		data, err := s.Store.ReadScan(r.PathValue("name"), at)
		if err != nil {
			fail(w, err)
			return
		}
		if json.Unmarshal(data, &reports[i]) != nil {
			fail(w, store.ErrNotScan)
			return
		}
	}
	writeJSON(w, http.StatusOK, diff.Compare(reports[0], reports[1]))
}

// importScan saves a result that the page has read from a file.
func (s *Server) importScan(w http.ResponseWriter, r *http.Request) {
	name, ok := newName(w, r)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, store.MaxScan))
	if err != nil {
		refuse(w, http.StatusBadRequest, "too_large", "too large, or interrupted")
		return
	}
	at, err := s.Store.Import(name, data)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, savedScan{store.ID(at), at})
}

// startScan answers at once. The list tells how it goes.
func (s *Server) startScan(w http.ResponseWriter, r *http.Request) {
	name, ok := newName(w, r)
	if !ok {
		return
	}
	var body struct {
		Host string `json:"host"`
		Sudo bool   `json:"sudo"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body) != nil {
		refuse(w, http.StatusBadRequest, "failed", "not JSON")
		return
	}
	// ssh would take a leading "-" for an option.
	if strings.HasPrefix(body.Host, "-") || strings.ContainsFunc(body.Host, func(c rune) bool { return unicode.IsControl(c) || unicode.IsSpace(c) }) {
		refuse(w, http.StatusBadRequest, "bad_host", "not a destination")
		return
	}
	if body.Host == "" {
		// Only "this machine" when it was saved as such, never by omission.
		m, err := s.Store.Machine(name)
		if err != nil || !m.Local && m.Host == "" {
			refuse(w, http.StatusBadRequest, "bad_host", "a destination is needed")
			return
		}
		body.Host = m.Host // the machine may be removed before the scan reads it
	}
	if !s.scans.start(name, body.Host, body.Sudo, s.Run) {
		refuse(w, http.StatusConflict, "scan_running", "a scan is running")
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

// stopScan stops a scan, or forgets one that failed.
func (s *Server) stopScan(w http.ResponseWriter, r *http.Request) {
	s.scans.stop(r.PathValue("name"))
	w.WriteHeader(http.StatusNoContent)
}

// newName reads the name of a machine that may not exist yet. It also asks for
// JSON, which a form of another website cannot send.
func newName(w http.ResponseWriter, r *http.Request) (string, bool) {
	if r.Header.Get("Content-Type") != "application/json" {
		refuse(w, http.StatusUnsupportedMediaType, "failed", "send application/json")
		return "", false
	}
	name := r.PathValue("name")
	if !store.ValidName(name) {
		refuse(w, http.StatusBadRequest, "bad_name", "not a name")
		return "", false
	}
	return name, true
}

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		refuse(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, store.ErrNotScan):
		refuse(w, http.StatusBadRequest, "not_a_scan", err.Error())
	default:
		refuse(w, http.StatusInternalServerError, "failed", err.Error())
	}
}

// refuse gives a code, which the page translates, and a text for what it has no
// words for. A new code goes to machines.errors in frontend/src/i18n/lang.
func refuse(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]string{"code": code, "message": message})
}

func writeScan(w http.ResponseWriter, scan []byte) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write(scan)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
