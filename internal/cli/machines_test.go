package cli

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/host/hosttest"
	"github.com/ArthurTab/boxray/internal/store"
)

// saveScan does what runScan does, on a fake machine.
func saveScan(t *testing.T, args ...string) (options, error) {
	t.Helper()
	o, err := parseScan(args, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.useMachine(); err != nil {
		return o, err
	}
	if code := scan(t.Context(), o, hosttest.New(t, t.TempDir()), nil, io.Discard, io.Discard); code != exitOK {
		t.Fatalf("exit code %d", code)
	}
	return o, nil
}

func TestSave(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	if _, err := saveScan(t, "--save", "pi", "--host", "user@pi", "--sudo"); err != nil {
		t.Fatal(err)
	}
	// The name is enough from now on.
	if o, err := saveScan(t, "--save", "pi"); err != nil || o.host != "user@pi" || !o.sudo {
		t.Errorf("got %+v, %v", o, err)
	}
	if _, err := saveScan(t, "--save", "pi", "--host", "user@other"); err == nil || !strings.Contains(err.Error(), "user@pi") {
		t.Errorf("another machine under the same name: %v", err)
	}
	if o, err := saveScan(t, "--save", "pi", "--sudo=false"); err != nil || o.sudo || o.machine.Sudo {
		t.Errorf("--sudo=false: got %+v, %v", o, err)
	}
	if o, err := saveScan(t, "--save", "pi", "--ask-sudo-password"); err != nil || !o.machine.Sudo {
		t.Errorf("--ask-sudo-password: got %+v, %v", o, err)
	}

	var stdout, stderr strings.Builder
	if code := Run(t.Context(), []string{"machines"}, &stdout, &stderr); code != exitOK || !strings.Contains(stdout.String(), "pi    user@pi") {
		t.Errorf("code %d, %s%s", code, stdout.String(), stderr.String())
	}
	if code := Run(t.Context(), []string{"machines", "remove", "pi"}, io.Discard, io.Discard); code != exitOK {
		t.Errorf("remove: code %d", code)
	}
	if code := Run(t.Context(), []string{"machines", "remove", "pi"}, io.Discard, io.Discard); code != exitNoResult {
		t.Errorf("remove again: code %d", code)
	}
}

func TestSaveImported(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	s, err := store.Open()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Import("pi", []byte(`{"schema_version":"1.0","scan":{"started_at":"2026-12-20T18:00:00Z"}}`)); err != nil {
		t.Fatal(err)
	}
	// It must not scan this machine instead.
	if _, err := saveScan(t, "--save", "pi"); err == nil {
		t.Error("scanned a machine whose address is not known")
	}
	if o, err := saveScan(t, "--save", "pi", "--host", "user@pi"); err != nil || o.machine.Host != "user@pi" {
		t.Errorf("got %+v, %v", o, err)
	}
}

func TestFailedScanSavesNothing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	o := options{save: "pi", host: "user@pi"}
	if err := o.useMachine(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	c := fake{func(ctx context.Context) (collector.Result, error) { return collector.Result{}, ctx.Err() }}
	if code := scan(ctx, o, hosttest.New(t, t.TempDir()), []collector.Collector{c}, io.Discard, io.Discard); code != exitNoResult {
		t.Errorf("exit code %d", code)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "boxray")); len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}
}
