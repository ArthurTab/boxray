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
	"slices"
	"strings"
	"syscall"
	"time"
)

// maxSessions stays below 10, the default MaxSessions of sshd.
const maxSessions = 8

// SSH is a remote machine, reached with the ssh program of this one so that the
// user's configuration, keys and known hosts apply unchanged.
type SSH struct {
	*target
	destination string
	args        []string // options common to every ssh invocation
	dir         string   // private directory of the control socket
	sessions    chan struct{}
}

// NewSSH connects to destination, which is anything ssh accepts. The caller must
// Close the result.
func NewSSH(ctx context.Context, destination string, opts Options) (*SSH, error) {
	s, err := connect(ctx, destination, opts)
	if err != nil {
		return nil, err
	}
	if err := s.setUp(ctx, "ssh"); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// connect opens the connection that every later command shares. extra holds ssh
// options, for tests.
func connect(ctx context.Context, destination string, opts Options, extra ...string) (*SSH, error) {
	// ssh would read a leading "-" as an option, and some options run commands.
	if destination == "" || strings.HasPrefix(destination, "-") {
		return nil, fmt.Errorf("%q is not an SSH destination", destination)
	}
	dir, err := os.MkdirTemp(socketDir(), "boxray-")
	if err != nil {
		return nil, fmt.Errorf("create the control socket directory: %w", err)
	}
	s := &SSH{
		destination: destination,
		dir:         dir,
		sessions:    make(chan struct{}, maxSessions),
		// These win over the user's configuration, where a RemoteCommand, a
		// terminal or a forwarding would break or outlive a scan. The target
		// has no use for the user's agent or display either.
		args: append(extra, "-S", filepath.Join(dir, "s"), "-T", "-a", "-x",
			"-o", "RemoteCommand=none", "-o", "ClearAllForwardings=yes"),
	}
	s.target = &target{opts: opts, exec: s.exec}

	// -f returns once authenticated, leaving the connection in the background.
	// ControlPersist ends it when unused, in case boxray is killed. It is long
	// enough to look up and type a sudo password.
	c := exec.CommandContext(ctx, "ssh", slices.Concat(s.args,
		[]string{"-o", "ControlMaster=yes", "-o", "ControlPersist=600", "-f", "-N", "--", destination})...)
	c.Stderr = opts.Stderr // ssh explains its failures better than boxray can
	// SIGKILL at a passphrase prompt would leave the terminal without echo.
	c.Cancel = func() error { return c.Process.Signal(syscall.SIGTERM) }
	c.WaitDelay = time.Second
	if err := c.Run(); err != nil {
		s.Close()
		if ctx.Err() != nil {
			err = ctx.Err()
		} else if errors.Is(err, exec.ErrNotFound) {
			err = errors.New("the ssh program is not installed")
		}
		return nil, fmt.Errorf("connect to %q: %w", destination, err)
	}
	return s, nil
}

// socketDir avoids a temporary directory that ssh could not use: the path of a
// socket is limited to about 100 bytes, and ssh expands "%" and "$" in it.
func socketDir() string {
	if dir := os.TempDir(); len(dir) <= 60 && !strings.ContainsAny(dir, "%$") {
		return dir
	}
	return "/tmp"
}

// Close ends the connection. It takes no context: it must also work after an
// interrupt.
func (s *SSH) Close() {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// It fails when the connection is already gone, which is fine.
	_ = exec.CommandContext(ctx, "ssh", slices.Concat(s.args, []string{"-O", "exit", "--", s.destination})...).Run()
	_ = os.RemoveAll(s.dir)
}

// command never prompts: BatchMode matters if the shared connection died and ssh
// opens a new one.
func (s *SSH) command(ctx context.Context, args ...string) *exec.Cmd {
	return exec.CommandContext(ctx, "ssh", slices.Concat(s.args,
		[]string{"-o", "ControlMaster=no", "-o", "BatchMode=yes"}, args)...)
}

func (s *SSH) exec(ctx context.Context, argv []string, stdin string) (Output, error) {
	select {
	case s.sessions <- struct{}{}:
		defer func() { <-s.sessions }()
	case <-ctx.Done():
		return Output{}, ctx.Err()
	}
	// env, not a VAR=value prefix: the login shell may not be a POSIX one.
	remote := quote(append([]string{"env", "LC_ALL=C"}, argv...))
	return runProcess(ctx, s.command(ctx, "--", s.destination, remote), stdin)
}

// quote builds the single string that ssh hands to the remote login shell. It is
// the only place where boxray builds one.
//
// Everything goes between single quotes, except single quotes and backslashes,
// which are escaped outside of them. A POSIX shell does not need that for
// backslashes, but fish does: there, 'a\' would leave the quote open. csh and
// tcsh cannot quote a newline: see probeScript.
func quote(argv []string) string {
	escape := strings.NewReplacer(`'`, `'\''`, `\`, `'\\'`)
	quoted := make([]string, len(argv))
	for i, arg := range argv {
		quoted[i] = "'" + escape.Replace(arg) + "'"
	}
	return strings.Join(quoted, " ")
}

func (s *SSH) ReadFile(ctx context.Context, name string) ([]byte, error) {
	if !path.IsAbs(name) {
		return nil, fmt.Errorf("read %s: %w", name, errNotAbsolute)
	}
	data, err := s.readFile(ctx, name, false)
	if errors.Is(err, fs.ErrPermission) && s.sudo != nil {
		return s.readFile(ctx, name, true)
	}
	return data, err
}

func (s *SSH) Glob(ctx context.Context, pattern string) ([]string, error) {
	return MatchGlob(pattern, func(dir string) ([]string, error) {
		names, err := s.readDir(ctx, dir, false)
		if errors.Is(err, fs.ErrPermission) && s.sudo != nil {
			return s.readDir(ctx, dir, true)
		}
		return names, err
	})
}

// Dial forwards one connection through `ssh -W`, whose standard input and output
// are one end of a socket pair. The other end is a real net.Conn, deadlines
// included.
func (s *SSH) Dial(ctx context.Context, address string) (net.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("dial %s: %w", address, err)
	}
	// -W also takes the path of a Unix socket, such as the one of Docker.
	if name, _, err := net.SplitHostPort(address); err != nil || strings.Contains(name, "/") {
		return nil, fmt.Errorf("dial %q: not a TCP address", address)
	}
	ours, theirs, err := socketPair()
	if err != nil {
		return nil, fmt.Errorf("dial %s: %w", address, err)
	}
	defer func() { _ = theirs.Close() }()
	// As with net.Dialer, ctx only covers the dialing.
	c := s.command(context.WithoutCancel(ctx), "-W", address, "--", s.destination)
	c.Stdin, c.Stdout = theirs, theirs
	if err := c.Start(); err != nil {
		_ = ours.Close()
		return nil, fmt.Errorf("dial %s: %w", address, err)
	}
	conn := &sshConn{Conn: ours, address: address, process: c.Process, exited: make(chan struct{})}
	go func() {
		conn.err = c.Wait()
		close(conn.exited)
	}()
	return conn, nil
}

func socketPair() (net.Conn, *os.File, error) {
	// The lock keeps a concurrent fork from inheriting the descriptors before
	// they are marked: the connection would then never look closed.
	syscall.ForkLock.RLock()
	fds, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err == nil {
		syscall.CloseOnExec(fds[0])
		syscall.CloseOnExec(fds[1])
	}
	syscall.ForkLock.RUnlock()
	if err != nil {
		return nil, nil, err
	}
	ours, theirs := os.NewFile(uintptr(fds[0]), "ssh"), os.NewFile(uintptr(fds[1]), "ssh")
	conn, err := net.FileConn(ours) // duplicates the descriptor
	_ = ours.Close()
	if err != nil {
		_ = theirs.Close()
		return nil, nil, err
	}
	return conn, theirs, nil
}

type sshConn struct {
	net.Conn
	address string
	process *os.Process
	exited  chan struct{}
	err     error // of the process, once exited is closed
}

// Read turns the end of a connection that was never made into an error.
func (c *sshConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	if errors.Is(err, io.EOF) {
		select {
		case <-c.exited:
			if c.err != nil {
				return n, fmt.Errorf("dial %s: refused by the target or by its SSH server", c.address)
			}
		case <-time.After(time.Second):
		}
	}
	return n, err
}

func (c *sshConn) Close() error {
	err := c.Conn.Close()
	_ = c.process.Kill()
	return err
}
