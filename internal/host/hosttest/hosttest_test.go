package hosttest

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/host"
)

// recorder notes failures instead of failing the real test.
type recorder struct {
	testing.TB
	failures int
}

func (r *recorder) Error(...any) { r.failures++ }

func fixture(t *testing.T) (*Host, *recorder) {
	t.Helper()
	dir := t.TempDir()
	for name, content := range map[string]string{
		"commands.json": `[{"args": ["docker", "--host", "unix:///var/run/docker.sock", "ps", "-aq", "--no-trunc"], "stdout": "out", "stderr": "err", "exit_code": 2},
			{"args": ["ss", "-H", "-a", "-n", "-t", "-u", "-p"], "error": "not_exist"}]`,
		"errors.json":              `{"/etc/secret": "permission", "/etc/none.d": "not_exist", "c1:/x": "permission"}`,
		"root/etc/app/a.conf":      "host",
		"containers/c1/etc/a.conf": "container",
	} {
		file := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	outside := filepath.Join(t.TempDir(), "outside")
	if err := os.WriteFile(outside, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "root", "link")); err != nil {
		t.Fatal(err)
	}
	r := &recorder{TB: t}
	return New(r, dir), r
}

func TestDeclared(t *testing.T) {
	h, r := fixture(t)
	ctx := t.Context()
	c1 := h.ContainerFS("docker", "c1")

	out, err := h.Run(ctx, host.Command{Args: strings.Fields("docker --host unix:///var/run/docker.sock ps -aq --no-trunc")})
	if err != nil || string(out.Stdout) != "out" || string(out.Stderr) != "err" || out.ExitCode != 2 {
		t.Errorf("Run: %+v, %v", out, err)
	}
	if _, err := h.Run(ctx, host.Command{Args: strings.Fields("ss -H -a -n -t -u -p")}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing command: %v", err)
	}
	if data, err := h.ReadFile(ctx, "/etc/app/a.conf"); err != nil || string(data) != "host" {
		t.Errorf("host file: %q, %v", data, err)
	}
	if data, err := c1.ReadFile(ctx, "/etc/a.conf"); err != nil || string(data) != "container" {
		t.Errorf("container file: %q, %v", data, err)
	}
	if _, err := h.ReadFile(ctx, "/etc/secret"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("host permission: %v", err)
	}
	if _, err := c1.ReadFile(ctx, "/x"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("container permission: %v", err)
	}
	if got, err := h.Glob(ctx, "/etc/app/*.conf"); err != nil || !slices.Equal(got, []string{"/etc/app/a.conf"}) {
		t.Errorf("Glob: %v, %v", got, err)
	}
	if _, err := h.Glob(ctx, "/etc/none.d/*"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing directory: %v", err)
	}
	if r.failures != 0 {
		t.Errorf("declared accesses failed the test %d times", r.failures)
	}
}

func TestUndeclaredFailsTheTest(t *testing.T) {
	for name, access := range map[string]func(*Host) error{
		"command": func(h *Host) error {
			_, err := h.Run(t.Context(), host.Command{Args: strings.Fields("ps -o pid=,ppid=,user=,comm=")})
			return err
		},
		"policy": func(h *Host) error {
			_, err := h.Run(t.Context(), host.Command{Args: []string{"ss", "-K"}})
			return err
		},
		"file":    func(h *Host) error { _, err := h.ReadFile(t.Context(), "/etc/other"); return err },
		"glob":    func(h *Host) error { _, err := h.Glob(t.Context(), "/other/*"); return err },
		"address": func(h *Host) error { _, err := h.Dial(t.Context(), "localhost:2019"); return err },
		"container": func(h *Host) error {
			_, err := h.ContainerFS("docker", "c2").ReadFile(t.Context(), "/etc/a.conf")
			return err
		},
		"container escape": func(h *Host) error {
			_, err := h.ContainerFS("docker", "../..").ReadFile(t.Context(), "/outside")
			return err
		},
		"link escape": func(h *Host) error { _, err := h.ReadFile(t.Context(), "/link"); return err },
		"escape":      func(h *Host) error { _, err := h.ReadFile(t.Context(), "/../commands.json"); return err },
	} {
		h, r := fixture(t)
		if err := access(h); err == nil || r.failures != 1 {
			t.Errorf("%s: err %v, %d failures", name, err, r.failures)
		}
	}
}
