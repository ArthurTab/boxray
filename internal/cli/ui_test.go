package cli

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestMain lets the test binary be boxray, for what runs os.Executable.
func TestMain(m *testing.M) {
	if os.Getenv("BOXRAY_TEST_RUN") != "" {
		os.Exit(Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

func TestScanMachine(t *testing.T) {
	t.Setenv("BOXRAY_TEST_RUN", "1")
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var stderr strings.Builder
	err := scanMachine(t.Context(), "pi", "ssh://127.0.0.1:1", true, &stderr) // nothing listens there
	if err == nil || !strings.Contains(stderr.String(), `scanning ssh://127.0.0.1:1 as "pi"`) || !strings.Contains(stderr.String(), "connect to") {
		t.Errorf("got %v, %s", err, &stderr)
	}
}

func TestUI(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stderr, w := io.Pipe()
	code := make(chan int, 1)
	go func() {
		code <- Run(ctx, []string{"ui", "--no-open", "../report/testdata/full.json"}, io.Discard, w)
	}()
	line := make([]byte, 200)
	n, err := stderr.Read(line)
	if err != nil {
		t.Fatal(err)
	}
	url := regexp.MustCompile(`http://127\.0\.0\.1:\d+/\w{20,}/`).FindString(string(line[:n]))
	resp, err := http.Get(url + "api/v1/scan")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if body, _ := io.ReadAll(resp.Body); !strings.Contains(string(body), "schema_version") {
		t.Errorf("got %s", body)
	}
	cancel()
	if got := <-code; got != exitOK {
		t.Errorf("got exit code %d", got)
	}
}

func TestUIRefuses(t *testing.T) {
	write := func(s string) string {
		path := filepath.Join(t.TempDir(), "x.json")
		if err := os.WriteFile(path, []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for want, args := range map[string][]string{
		"no such file": {"missing.json"},
		"not a result": {write(`{"a":1}`)},
		"format":       {write(`{"schema_version":"2.0"}`)},
		"usage":        {"a", "b"},
	} {
		var stderr strings.Builder
		if code := Run(t.Context(), append([]string{"ui", "--no-open"}, args...), io.Discard, &stderr); code == exitOK || !strings.Contains(stderr.String(), want) {
			t.Errorf("%s: got %d, %s", want, code, stderr.String())
		}
	}
}
