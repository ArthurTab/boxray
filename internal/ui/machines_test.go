package ui

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ArthurTab/boxray/internal/store"
)

const result = `{"schema_version":"1.5","scan":{"started_at":"2026-12-20T18:00:00Z"},"nodes":[]}`

// call sends what the page would, headers of the browser included.
func call(s *Server, method, path, body string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/token/api/v1/"+path, strings.NewReader(body))
	r.Host = "127.0.0.1:4000"
	r.Header.Set("Sec-Fetch-Site", "same-origin")
	r.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(headers); i += 2 {
		r.Header.Set(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

func list(t *testing.T, s *Server) []machine {
	t.Helper()
	var machines []machine
	w := call(s, "GET", "machines", "")
	if err := json.Unmarshal(w.Body.Bytes(), &machines); w.Code != 200 || err != nil {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	return machines
}

func TestScanMachine(t *testing.T) {
	saved := store.At(t.TempDir())
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		var result error
		s := New(ctx, Options{Token: "token", Store: saved, Run: func(ctx context.Context, name, host string, sudo bool, stderr io.Writer) error {
			select {
			case <-time.After(time.Second):
			case <-ctx.Done():
				return ctx.Err()
			}
			if name != "pi" || host != "user@pi" || !sudo {
				t.Errorf("got %q %q %v", name, host, sudo)
			}
			if result != nil {
				_, _ = io.WriteString(stderr, "Permission denied")
				return result
			}
			f, err := saved.Create(store.Machine{Name: name, Host: host, Sudo: sudo}, time.Now())
			if err != nil {
				return err
			}
			return f.Commit()
		}})
		start := func(want int) {
			t.Helper()
			if w := call(s, "PUT", "machines/pi/running", `{"host":"user@pi","sudo":true}`); w.Code != want {
				t.Fatalf("start: %d %s", w.Code, w.Body)
			}
		}

		result = errors.New("exit status 1")
		start(202)
		start(409)
		if m := list(t, s); len(m) != 1 || !m[0].Running || m[0].Saved || m[0].Host != "user@pi" {
			t.Errorf("while it runs: %+v", m)
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if m := list(t, s); len(m) != 1 || m[0].Running || m[0].Failure != "Permission denied" {
			t.Errorf("after a failure: %+v", m)
		}

		result = nil
		start(202)
		if w := call(s, "DELETE", "machines/pi", ""); w.Code != 409 {
			t.Errorf("removed during a scan: %d", w.Code)
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		m := list(t, s)
		if len(m) != 1 || !m[0].Saved || m[0].Failure != "" || len(m[0].Scans) != 1 {
			t.Fatalf("after a success: %+v", m)
		}

		start(202)
		if w := call(s, "DELETE", "machines/pi/running", ""); w.Code != 204 {
			t.Errorf("stop: %d", w.Code)
		}
		synctest.Wait()
		if m := list(t, s); m[0].Running || m[0].Failure != "" {
			t.Errorf("after a stop: %+v", m)
		}

		start(202)
		cancel() // Ctrl-C
		s.Wait()
	})
}

func TestImportAndRemove(t *testing.T) {
	s := New(t.Context(), Options{Token: "token", Store: store.At(t.TempDir())})
	if w := call(s, "POST", "machines/pi/scans", result); w.Code != 201 || !strings.Contains(w.Body.String(), "2026-12-20T18-00-00Z") {
		t.Fatalf("import: %d %s", w.Code, w.Body)
	}
	if w := call(s, "GET", "machines/pi/scans/2026-12-20T18-00-00Z", ""); w.Code != 200 || w.Body.String() != result {
		t.Errorf("read: %d %s", w.Code, w.Body)
	}
	// Nobody said where it is, and it must not mean "this machine".
	if w := call(s, "PUT", "machines/pi/running", `{}`); w.Code != 400 {
		t.Errorf("scan without an address: %d", w.Code)
	}
	if w := call(s, "DELETE", "machines/pi", ""); w.Code != 204 || len(list(t, s)) != 0 {
		t.Errorf("remove: %d", w.Code)
	}
}

func TestRefuses(t *testing.T) {
	s := New(t.Context(), Options{Token: "token", Store: store.At(t.TempDir()), Run: func(context.Context, string, string, bool, io.Writer) error {
		t.Error("scanned")
		return nil
	}})
	const start, good = "machines/pi/running", `{"host":"user@pi"}`
	for _, tt := range []struct {
		name, method, path, body string
		headers                  []string
		want                     int
	}{
		{"another website", "PUT", start, good, []string{"Sec-Fetch-Site", "cross-site"}, 403},
		{"another port of this machine", "PUT", start, good, []string{"Sec-Fetch-Site", "same-site"}, 403},
		{"an old browser on another website", "PUT", start, good, []string{"Sec-Fetch-Site", "", "Origin", "https://evil.example.com"}, 403},
		{"another website deletes", "DELETE", "machines/pi", "", []string{"Sec-Fetch-Site", "cross-site"}, 403},
		{"a form", "POST", "machines/pi/scans", result, []string{"Content-Type", "text/plain"}, 415},
		{"an option of ssh", "PUT", start, `{"host":"-oProxyCommand=x"}`, nil, 400},
		{"two words", "PUT", start, `{"host":"pi x"}`, nil, 400},
		{"no address", "PUT", start, `{}`, nil, 400},
		{"not JSON", "PUT", start, `?`, nil, 400},
		{"a bad name", "PUT", "machines/Pi/running", good, nil, 400},
		{"a path as a name", "PUT", "machines/..%2Fx/running", good, nil, 400},
		{"a path to delete", "DELETE", "machines/..%2Fx", "", nil, 404},
		{"a path as a scan", "GET", "machines/pi/scans/..%2Fmachine", "", nil, 404},
		{"not a result", "POST", "machines/pi/scans", `{}`, nil, 400},
	} {
		if w := call(s, tt.method, tt.path, tt.body, tt.headers...); w.Code != tt.want {
			t.Errorf("%s: got %d, want %d", tt.name, w.Code, tt.want)
		}
	}
}

func TestOpenOnce(t *testing.T) {
	s := New(t.Context(), Options{Token: "token"})
	for _, tt := range []struct {
		path string
		want int
	}{{"/open/x", 404}, {s.OpenPath(), 303}, {s.OpenPath(), 404}} {
		r := httptest.NewRequest("GET", tt.path, nil)
		r.Host = "localhost"
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != tt.want {
			t.Errorf("%s: got %d", tt.path, w.Code)
		}
	}
}

func TestOpenExpires(t *testing.T) {
	open := func(s *Server, path string) int {
		r := httptest.NewRequest("GET", path, nil)
		r.Host = "localhost"
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w.Code
	}
	synctest.Test(t, func(t *testing.T) {
		s := New(t.Context(), Options{Token: "token"})
		time.Sleep(openWithin + time.Second)
		if code := open(s, s.OpenPath()); code != 404 {
			t.Errorf("late: got %d", code)
		}
	})
	s := New(t.Context(), Options{Token: "token"})
	if code := open(s, "/token/"); code != 200 {
		t.Errorf("the page: got %d", code)
	}
	if code := open(s, s.OpenPath()); code != 404 {
		t.Errorf("after the page was shown: got %d", code)
	}
}

func TestScanWithSavedOrTriedAddress(t *testing.T) {
	saved := store.At(t.TempDir())
	f, err := saved.Create(store.Machine{Name: "known", Host: "user@known"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Commit(); err != nil {
		t.Fatal(err)
	}
	if _, err := saved.Import("pi", []byte(result)); err != nil {
		t.Fatal(err)
	}
	s := New(t.Context(), Options{Token: "token", Store: saved, Run: func(_ context.Context, name, host string, _ bool, _ io.Writer) error {
		if host != "user@"+name {
			t.Errorf("%s: got the address %q", name, host)
		}
		return errors.New("failed")
	}})
	call(s, "PUT", "machines/known/running", `{}`)
	call(s, "PUT", "machines/pi/running", `{"host":"user@pi","sudo":true}`)
	s.Wait()
	if m := list(t, s); len(m) != 2 || m[1].Host != "user@pi" || !m[1].Sudo || m[1].Failure == "" {
		t.Errorf("got %+v", m)
	}
}

func TestTail(t *testing.T) {
	var out tail
	_, _ = out.Write([]byte(strings.Repeat("a", maxOutput)))
	_, _ = out.Write([]byte("end"))
	if len(out) != maxOutput || !strings.HasSuffix(string(out), "aend") {
		t.Errorf("got %d bytes", len(out))
	}
}

func TestCompareScans(t *testing.T) {
	s := New(t.Context(), Options{Token: "token", Store: store.At(t.TempDir())})
	for _, body := range []string{result, strings.NewReplacer("-20T", "-21T", `"nodes":[]`, `"nodes":[{"id":"domain:x","kind":"domain","name":"x"}]`).Replace(result)} {
		if w := call(s, "POST", "machines/pi/scans", body); w.Code != 201 {
			t.Fatalf("import: %d %s", w.Code, w.Body)
		}
	}
	var got struct{ Added []struct{ ID string } }
	w := call(s, "GET", "machines/pi/scans/2026-12-21T18-00-00Z/since/2026-12-20T18-00-00Z", "")
	if err := json.Unmarshal(w.Body.Bytes(), &got); w.Code != 200 || err != nil || len(got.Added) != 1 || got.Added[0].ID != "domain:x" {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	for _, path := range []string{"2026-12-21T18-00-00Z/since/x", "2026-12-21T18-00-00Z/since/2020-12-20T18-00-00Z"} {
		if w := call(s, "GET", "machines/pi/scans/"+path, ""); w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
}
