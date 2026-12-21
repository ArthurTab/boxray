package host

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// Local is the machine boxray runs on.
type Local struct{ info Info }

// NewLocal returns ErrNotLinux when this machine does not run Linux.
func NewLocal(ctx context.Context) (*Local, error) {
	if runtime.GOOS != "linux" {
		return nil, fmt.Errorf("this machine runs %s: %w", runtime.GOOS, ErrNotLinux)
	}
	name, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("read host name: %w", err)
	}
	l := &Local{}
	osRelease, err := l.ReadFile(ctx, "/etc/os-release")
	if err != nil {
		// Without either file, parseOSRelease falls back to "linux".
		osRelease, _ = l.ReadFile(ctx, "/usr/lib/os-release")
	}
	// An unknown kernel version is not worth failing a scan.
	kernel, _ := l.ReadFile(ctx, "/proc/sys/kernel/osrelease")
	l.info = Info{
		Name:      name,
		OS:        parseOSRelease(osRelease),
		Kernel:    strings.TrimSpace(string(kernel)),
		Arch:      runtime.GOARCH,
		Transport: "local",
		Elevated:  os.Geteuid() == 0,
	}
	return l, nil
}

func (l *Local) Info() Info { return l.info }

func (l *Local) ReadFile(ctx context.Context, path string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	// Checked before opening: merely opening some devices has side effects.
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("read %s: not a regular file", path)
	}
	// O_NONBLOCK: a FIFO swapped in after the check must not hang the scan.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	// The size in st is no use here: it is 0 for everything in /proc.
	data, err := io.ReadAll(io.LimitReader(f, MaxRead+1))
	if err != nil {
		return nil, err
	}
	if len(data) > MaxRead {
		return nil, fmt.Errorf("read %s: %w", path, ErrTooLarge)
	}
	return data, nil
}

func (l *Local) Glob(ctx context.Context, pattern string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("glob %s: %w", pattern, err)
	}
	return MatchGlob(pattern, os.ReadDir)
}

// Run does not elevate yet: Privileged only matters once --sudo exists.
func (l *Local) Run(ctx context.Context, cmd Command) (Output, error) {
	if err := checkPolicy(cmd.Args); err != nil {
		return Output{}, err
	}
	return run(ctx, cmd.Args)
}

// run executes argv without consulting the policy.
func run(ctx context.Context, argv []string) (Output, error) {
	var stdout, stderr limitedBuffer
	c := exec.CommandContext(ctx, argv[0], argv[1:]...)
	c.Env = append(os.Environ(), "LC_ALL=C")
	c.Stdout, c.Stderr = &stdout, &stderr
	c.WaitDelay = time.Second // do not wait for orphans that keep the pipes open
	err := c.Run()

	fail := func(err error) (Output, error) {
		return Output{}, fmt.Errorf("run %s: %w", argv[0], err)
	}
	if stdout.full || stderr.full {
		return fail(ErrTooLarge)
	}
	if err != nil {
		// A killed command looks like a failed one, so look at ctx first.
		if ctx.Err() != nil {
			return fail(ctx.Err())
		}
		// exec.ErrNotFound does not match fs.ErrNotExist on its own.
		if errors.Is(err, exec.ErrNotFound) {
			return fail(fs.ErrNotExist)
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) || !exit.Exited() {
			return fail(err)
		}
	}
	return Output{
		Stdout:   stdout.buf.Bytes(),
		Stderr:   stderr.buf.Bytes(),
		ExitCode: c.ProcessState.ExitCode(),
	}, nil
}

func (l *Local) Dial(ctx context.Context, address string) (net.Conn, error) {
	var d net.Dialer
	return d.DialContext(ctx, "tcp", address)
}

// ContainerFS is not implemented until a collector reads container files.
func (l *Local) ContainerFS(_, _ string) FS { return unsupportedFS{} }

type unsupportedFS struct{}

func (unsupportedFS) ReadFile(context.Context, string) ([]byte, error) {
	return nil, fmt.Errorf("read container file: %w", errors.ErrUnsupported)
}

func (unsupportedFS) Glob(context.Context, string) ([]string, error) {
	return nil, fmt.Errorf("list container files: %w", errors.ErrUnsupported)
}

// limitedBuffer refuses to grow past MaxRead. buf is not embedded: that would
// expose ReadFrom, which io.Copy prefers and which has no limit.
type limitedBuffer struct {
	buf  bytes.Buffer
	full bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > MaxRead {
		b.full = true
		return 0, ErrTooLarge
	}
	return b.buf.Write(p)
}
