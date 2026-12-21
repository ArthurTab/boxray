// Package hosttest provides a host.Host that replays recorded fixtures.
//
// A fixture directory holds, all optional:
//
//	host.json         host.Info, where it differs from the default
//	commands.json     [{"args": [...], "stdout": "", "stderr": "", "exit_code": 0, "error": ""}]
//	errors.json       {"/path": "permission", "<container id>:/path": "not_exist"}
//	root/             files on the machine
//	containers/<id>/  files per container
//
// Symbolic links must be relative and stay inside the fixture. Following one out
// of it would read the contributor's own machine.
//
// "error" is "not_exist" or "permission". Any access the fixture does not
// declare fails the test: it is a bug, or a missing fixture.
package hosttest

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/ArthurTab/boxray/internal/host"
)

type command struct {
	Args     []string `json:"args"`
	Stdout   string   `json:"stdout"`
	Stderr   string   `json:"stderr"`
	ExitCode int      `json:"exit_code"`
	Error    string   `json:"error"`
}

// Host replays one fixture directory.
type Host struct {
	fixtureFS
	HostInfo host.Info // returned by Info; tests may change it
	commands []command
}

var _ host.Host = (*Host)(nil)

// New loads the fixture in dir.
func New(t testing.TB, dir string) *Host {
	t.Helper()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	t.Cleanup(func() { _ = root.Close() })
	h := &Host{
		fixtureFS: fixtureFS{t: t, fixture: root, base: "root", errors: map[string]string{}},
		HostInfo:  host.Info{Name: "test", OS: "debian", Kernel: "6.12.0", Arch: "arm64", Transport: "local"},
	}
	load(t, filepath.Join(dir, "host.json"), &h.HostInfo)
	load(t, filepath.Join(dir, "commands.json"), &h.commands)
	load(t, filepath.Join(dir, "errors.json"), &h.errors)
	return h
}

func load(t testing.TB, file string, into any) {
	t.Helper()
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	if err == nil {
		err = json.Unmarshal(data, into)
	}
	if err != nil {
		t.Fatalf("load fixture %s: %v", file, err)
	}
}

func (h *Host) Info() host.Info { return h.HostInfo }

func (h *Host) Run(_ context.Context, cmd host.Command) (host.Output, error) {
	if err := host.CheckPolicy(cmd.Args); err != nil {
		h.t.Error(err)
		return host.Output{}, err
	}
	for _, c := range h.commands {
		if !slices.Equal(c.Args, cmd.Args) {
			continue
		}
		if c.Error != "" {
			return host.Output{}, fmt.Errorf("run %s: %w", c.Args[0], h.declared(c.Error))
		}
		return host.Output{Stdout: []byte(c.Stdout), Stderr: []byte(c.Stderr), ExitCode: c.ExitCode}, nil
	}
	return host.Output{}, h.undeclared("command %q", cmd.Args)
}

// Dial always fails the test: no fixture format exists for it yet.
func (h *Host) Dial(_ context.Context, address string) (net.Conn, error) {
	return nil, h.undeclared("address %s", address)
}

func (h *Host) ContainerFS(_, id string) host.FS {
	c := h.fixtureFS
	c.base = path.Join("containers", id)
	c.prefix = id + ":"
	return c
}

type fixtureFS struct {
	t       testing.TB
	fixture *os.Root // refuses to read outside the fixture
	base    string   // of this file system, inside the fixture
	prefix  string   // of this file system's keys in errors
	errors  map[string]string
}

func (f fixtureFS) ReadFile(_ context.Context, name string) ([]byte, error) {
	if kind, ok := f.errors[f.prefix+name]; ok {
		return nil, fmt.Errorf("read %s: %w", name, f.declared(kind))
	}
	data, err := f.fixture.ReadFile(f.real(name))
	if err != nil {
		return nil, f.undeclared("file %s%s", f.prefix, name)
	}
	return data, nil
}

func (f fixtureFS) Glob(_ context.Context, pattern string) ([]string, error) {
	return host.MatchGlob(pattern, func(dir string) ([]string, error) {
		if kind, ok := f.errors[f.prefix+dir]; ok {
			return nil, f.declared(kind)
		}
		entries, err := fs.ReadDir(f.fixture.FS(), f.real(dir))
		if err != nil {
			return nil, f.undeclared("directory %s%s", f.prefix, dir)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return names, nil
	})
}

// real maps an absolute path on the target to a path inside the fixture.
func (f fixtureFS) real(name string) string {
	return path.Join(f.base, path.Clean("/"+name))
}

func (f fixtureFS) declared(kind string) error {
	switch kind {
	case "not_exist":
		return fs.ErrNotExist
	case "permission":
		return fs.ErrPermission
	}
	return f.undeclared("error kind %q", kind)
}

// undeclared uses Errorf, not Fatalf: collectors run in their own goroutines.
func (f fixtureFS) undeclared(format string, args ...any) error {
	err := fmt.Errorf("not in the fixture: "+format, args...)
	f.t.Error(err)
	return err
}
