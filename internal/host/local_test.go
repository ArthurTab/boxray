package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func write(t *testing.T, path string, size int64) {
	t.Helper()
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, size); err != nil {
		t.Fatal(err)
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

func TestPolicyRejects(t *testing.T) {
	l := newLocal(Options{})
	id := strings.Repeat("a", 64)
	inspect := []string{"docker", "--host", "unix:///var/run/docker.sock", "inspect", "--type", "container", "--format", ContainerInspectFormat, "--"}
	if err := CheckPolicy(append(slices.Clone(inspect), id)); err != nil {
		t.Error(err)
	}
	for _, argv := range [][]string{
		nil,
		{"sh", "-c", "BOXRAY_TEST_SECRET"},
		{"ss", "-K"},
		{"/tmp/ss", "-H", "-a", "-n", "-t", "-u", "-p"},
		{"docker", "exec", id, "sh"},
		{"docker", "inspect", id}, // would print the environment
		inspect,
		{"docker", "--host", "tcp://192.0.2.1:2375", "ps", "-aq", "--no-trunc"},
		append(slices.Clone(inspect), id, "--size"),
		append(slices.Clone(inspect), "-f", id),
	} {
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
