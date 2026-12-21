package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// Local is the machine boxray runs on.
type Local struct{ *target }

// NewLocal returns ErrNotLinux when this machine does not run Linux.
func NewLocal(ctx context.Context, opts Options) (*Local, error) {
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("this machine runs %s: %w", runtime.GOOS, ErrNotLinux)
	}
	l := newLocal(opts)
	if err := l.setUp(ctx, "local"); err != nil {
		return nil, err
	}
	return l, nil
}

func newLocal(opts Options) *Local {
	return &Local{&target{opts: opts, exec: func(ctx context.Context, argv []string, stdin string) (Output, error) {
		c := exec.CommandContext(ctx, argv[0], argv[1:]...)
		// Only what programs need to work: DOCKER_HOST, for one, would make
		// docker describe another machine.
		c.Env = []string{"LC_ALL=C"}
		for _, name := range []string{"PATH", "HOME", "USER", "LOGNAME", "XDG_RUNTIME_DIR"} {
			if v, ok := os.LookupEnv(name); ok {
				c.Env = append(c.Env, name+"="+v)
			}
		}
		return runProcess(ctx, c, stdin)
	}}}
}

func (l *Local) ReadFile(ctx context.Context, name string) ([]byte, error) {
	if !path.IsAbs(name) {
		return nil, fmt.Errorf("read %s: %w", name, errNotAbsolute)
	}
	data, err := withContext(ctx, func() ([]byte, error) { return readFile(name) })
	if errors.Is(err, fs.ErrPermission) && l.sudo != nil {
		return l.readFile(ctx, name, true)
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return data, nil
}

func (l *Local) Glob(ctx context.Context, pattern string) ([]string, error) {
	return MatchGlob(pattern, func(dir string) ([]string, error) {
		names, err := withContext(ctx, func() ([]string, error) { return readDir(dir) })
		if errors.Is(err, fs.ErrPermission) && l.sudo != nil {
			return l.readDir(ctx, dir, true)
		}
		return names, err
	})
}

func (l *Local) Dial(ctx context.Context, address string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", address)
}

// withContext stops waiting for f when ctx ends. File operations cannot be
// interrupted, and a dead network mount blocks them forever: f is then left
// behind until boxray exits.
func withContext[T any](ctx context.Context, f func() (T, error)) (T, error) {
	type result struct {
		value T
		err   error
	}
	var zero T
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	done := make(chan result, 1)
	go func() {
		v, err := f()
		done <- result{v, err}
	}()
	select {
	case r := <-done:
		return r.value, r.err
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

func readDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names, nil
}

func readFile(path string) ([]byte, error) {
	if err := checkPath(path); err != nil {
		return nil, err
	}
	// Checked before opening: merely opening some devices has side effects.
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errNotRegular
	}
	// O_NONBLOCK: opening a FIFO swapped in after the check must not block.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return readRegular(f)
}

// checkPath refuses what leads to /proc, /sys or /dev. Some files there look
// regular, but reading them blocks or consumes data, as with /proc/kmsg. The
// owner of a configuration file can turn it into a link to one.
func checkPath(name string) error {
	real, err := filepath.EvalSymlinks(name)
	if err != nil {
		return err
	}
	for _, dir := range []string{"/proc/", "/sys/", "/dev/"} {
		if strings.HasPrefix(real, dir) {
			return errNotRegular
		}
	}
	return nil
}

// readRegular checks the type again, on the open file: the owner of the path
// may have replaced it since the first check, and reading a FIFO can block.
func readRegular(f *os.File) ([]byte, error) {
	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errNotRegular
	}
	// The size in st is no use here: it is 0 for everything in /proc.
	data, err := io.ReadAll(io.LimitReader(f, MaxRead+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxRead {
		return nil, ErrTooLarge
	}
	return data, nil
}
