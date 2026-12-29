package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/store"
)

func TestDiff(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	s, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	const before = `{"schema_version":"1.6","scan":{"started_at":"2026-12-20T18:00:00Z"},"problems":[],
		"nodes":[{"id":"container:docker/db","kind":"container","name":"db","listens":[{"address":"127.0.0.1","port":5432,"protocol":"tcp","reach":"loopback"}]}]}`
	const after = `{"schema_version":"1.6","scan":{"started_at":"2026-12-21T18:00:00Z"},
		"problems":[{"code":"database_open","node":"container:docker/db","message":"is open.","fix":"Close it."}],
		"nodes":[{"id":"container:docker/db","kind":"container","name":"db","listens":[{"address":"0.0.0.0","port":5432,"protocol":"tcp","reach":"any"}]},
		{"id":"container:docker/x","kind":"container","name":"evil\u001b[2J"}]}`
	const want = "! container db is open.\n    Close it.\n+ container evil?[2J\n~ container db: port 5432/tcp: local -> open\n"

	run := func(args ...string) (int, string, string) {
		var stdout, stderr strings.Builder
		code := Run(t.Context(), append([]string{"diff"}, args...), &stdout, &stderr)
		return code, stdout.String(), stderr.String()
	}
	if code, _, _ := run("pi"); code != exitNoResult {
		t.Errorf("unknown machine: code %d", code)
	}
	if _, err := s.Import("pi", []byte(before)); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := run("pi"); code != exitNoResult || !strings.Contains(stderr, "scan it again") {
		t.Errorf("one scan: code %d, %s", code, stderr)
	}
	if _, err := s.Import("pi", []byte(after)); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := run("pi"); code != exitOK || stdout != want {
		t.Errorf("code %d, got:\n%s%s", code, stdout, stderr)
	}

	file := filepath.Join(t.TempDir(), "a.json")
	if err := os.WriteFile(file, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := run(file, file); code != exitOK || stdout != "" || !strings.Contains(stderr, "nothing changed") {
		t.Errorf("same file: code %d, %s%s", code, stdout, stderr)
	}
	for _, args := range [][]string{{}, {"--x"}, {"a", "b", "c"}} {
		if code, _, _ := run(args...); code != exitUsage {
			t.Errorf("%q: code %d", args, code)
		}
	}
}
