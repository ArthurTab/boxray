package host

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

var _ Host = (*Local)(nil)

func write(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
	}
}

func TestReadFile(t *testing.T) {
	dir := t.TempDir()
	l := &Local{}
	at := func(name string) string { return filepath.Join(dir, name) }
	write(t, at("max"), MaxRead)
	write(t, at("over"), MaxRead+1)
	if err := syscall.Mkfifo(at("fifo"), 0o600); err != nil {
		t.Fatal(err)
	}

	if data, err := l.ReadFile(t.Context(), at("max")); err != nil || len(data) != MaxRead {
		t.Errorf("file at the limit: %d bytes, %v", len(data), err)
	}
	if _, err := l.ReadFile(t.Context(), at("over")); !errors.Is(err, ErrTooLarge) {
		t.Errorf("file over the limit: %v", err)
	}
	if _, err := l.ReadFile(t.Context(), at("missing")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	if _, err := l.ReadFile(t.Context(), at("fifo")); err == nil {
		t.Error("a FIFO was read")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := l.ReadFile(ctx, at("max")); !errors.Is(err, context.Canceled) {
		t.Errorf("cancelled context: %v", err)
	}
}

// A FIFO that replaces a regular file between the check and the open.
func TestReadRegularRejectsFIFO(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(path, os.O_RDWR, 0) // a writer exists: a read would block
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if _, err := readRegular(f); !errors.Is(err, errNotRegular) {
		t.Errorf("got %v", err)
	}
}

func TestWithContextDoesNotWait(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Millisecond)
	defer cancel()
	stuck := make(chan struct{})
	defer close(stuck)
	_, err := withContext(ctx, func() (int, error) { <-stuck; return 0, nil })
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
}

func TestPermissionDenied(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	dir := t.TempDir()
	l := &Local{}
	file, locked := filepath.Join(dir, "file"), filepath.Join(dir, "locked")
	if err := os.WriteFile(file, nil, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := l.ReadFile(t.Context(), file); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("ReadFile: %v", err)
	}
	if _, err := l.Glob(t.Context(), locked+"/*"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Glob: %v", err)
	}
}

func TestGlob(t *testing.T) {
	dir := t.TempDir()
	l := &Local{}
	for _, name := range []string{"b.conf", "a.conf", ".hidden.conf", "other"} {
		write(t, filepath.Join(dir, name), 0)
	}
	for pattern, want := range map[string][]string{
		"*.conf":  {"a.conf", "b.conf"},
		".*.conf": {".hidden.conf"},
		"other":   {"other"},
		"*.none":  nil,
	} {
		got, err := l.Glob(t.Context(), dir+"/"+pattern)
		for i := range got {
			got[i] = filepath.Base(got[i])
		}
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %v, %v; want %v", pattern, got, err, want)
		}
	}
	if _, err := l.Glob(t.Context(), dir+"/missing/*"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing directory: %v", err)
	}
	for _, pattern := range []string{dir + "/*/x", dir + "/[", dir + "/a["} {
		if _, err := l.Glob(t.Context(), pattern); err == nil {
			t.Errorf("%s: want an error", pattern)
		}
	}
}

func TestRun(t *testing.T) {
	sh := func(ctx context.Context, script string) (Output, error) {
		return run(ctx, []string{"sh", "-c", script})
	}

	out, err := sh(t.Context(), `echo "$LC_ALL"; echo oops >&2; exit 3`)
	if err != nil || string(out.Stdout) != "C\n" || string(out.Stderr) != "oops\n" || out.ExitCode != 3 {
		t.Errorf("non-zero exit: %+v, %v", out, err)
	}
	if _, err := run(t.Context(), []string{"boxray-no-such-program"}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing program: %v", err)
	}
	if _, err := sh(t.Context(), "kill -9 $$"); err == nil {
		t.Error("a command killed by a signal is not an Output")
	}
	if out, err := sh(t.Context(), "head -c 1000000 /dev/zero"); err != nil || len(out.Stdout) != 1000000 {
		t.Errorf("large output: %d bytes, %v", len(out.Stdout), err)
	}
	if _, err := sh(t.Context(), "cat /dev/zero"); !errors.Is(err, ErrTooLarge) {
		t.Errorf("endless output: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := sh(ctx, "sleep 10"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("timeout: %v", err)
	}
}

func TestPolicyRejects(t *testing.T) {
	l := &Local{}
	for _, argv := range [][]string{nil, {"sh", "-c", "BOXRAY_TEST_SECRET"}} {
		_, err := l.Run(t.Context(), Command{Args: argv})
		if !errors.Is(err, ErrNotAllowed) {
			t.Errorf("%v: %v", argv, err)
		} else if strings.Contains(err.Error(), "BOXRAY_TEST_SECRET") {
			t.Error("the error repeats the arguments")
		}
	}
}

func TestParseOSRelease(t *testing.T) {
	for in, want := range map[string]string{
		"NAME=\"Debian\"\nVERSION_ID=\"13\"\nID=debian\n": "debian",
		"ID=\"opensuse-leap\"\r\nID_LIKE=suse":            "opensuse-leap",
		"ID='alpine'":                                     "alpine",
		"NAME=x\n#ID=no\n":                                "linux",
		"":                                                "linux",
	} {
		if got := parseOSRelease([]byte(in)); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func FuzzParseOSRelease(f *testing.F) {
	f.Add([]byte("ID=\"debian\"\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		if parseOSRelease(data) == "" {
			t.Error("empty ID")
		}
	})
}
