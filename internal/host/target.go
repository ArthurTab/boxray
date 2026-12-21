package host

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os/exec"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Options apply to both transports.
type Options struct {
	Sudo bool // run privileged commands through sudo
	// AskPassword is called once, and only if sudo needs a password. When it is
	// nil, such a sudo is an error.
	AskPassword func(context.Context) (string, error)
	// Log receives each command before it runs on the target. It may be called
	// from several goroutines at once.
	Log func(argv []string)
	// Stderr shows what ssh says while connecting. Local ignores it.
	Stderr io.Writer
}

// ErrSudoPassword means that sudo is not usable without a password.
var ErrSudoPassword = errors.New("sudo needs a password")

var (
	errNotRegular  = errors.New("not a regular file")
	errNotAbsolute = errors.New("not an absolute path")
)

// target is what both transports share once they can run a command.
type target struct {
	exec func(ctx context.Context, argv []string, stdin string) (Output, error)
	opts Options
	info Info
	// sudo goes before privileged commands. It is nil when boxray is already
	// root or when the user did not enable elevation.
	sudo     []string
	password string // for the standard input of sudo; "" when it needs none
}

func (t *target) Info() Info { return t.info }

func (t *target) Run(ctx context.Context, cmd Command) (Output, error) {
	if err := CheckPolicy(cmd.Args); err != nil {
		return Output{}, err
	}
	return t.run(ctx, cmd.Args, cmd.Privileged)
}

// run does not consult the policy. Its errors name the program only: arguments
// could hold a secret.
func (t *target) run(ctx context.Context, argv []string, privileged bool) (Output, error) {
	fail := func(err error) (Output, error) {
		return Output{}, fmt.Errorf("run %s: %w", argv[0], err)
	}
	full, stdin := argv, ""
	elevated := privileged && t.sudo != nil
	if elevated {
		full, stdin = slices.Concat(t.sudo, argv), t.password
	}
	if t.opts.Log != nil {
		t.opts.Log(full)
	}
	out, err := t.exec(ctx, full, stdin)
	if err != nil {
		return fail(err)
	}
	// Exit codes with which env, a shell and ssh report their own failures. Over
	// SSH they are all there is, so they mean the same thing in both transports.
	switch out.ExitCode {
	case 126:
		return fail(fs.ErrPermission)
	case 127:
		return fail(fs.ErrNotExist)
	case 255:
		return fail(errors.New("connection lost, or exit code 255"))
	}
	if last := lastLine(out.Stderr); elevated && out.ExitCode == 1 &&
		strings.HasPrefix(last, "sudo: ") && strings.HasSuffix(last, "command not found") {
		return fail(fs.ErrNotExist)
	}
	return out, nil
}

// setUp identifies the target and checks that elevation works if it was asked
// for, so that a wrong password is tried once and not by every command.
func (t *target) setUp(ctx context.Context, transport string) error {
	out, err := t.run(ctx, []string{"sh", "-c", probeScript}, false)
	if err != nil {
		return fmt.Errorf("identify the target: %w", err)
	}
	info, uid, err := parseProbe(out.Stdout)
	if err != nil {
		return fmt.Errorf("identify the target: %w", err)
	}
	info.Transport = transport
	t.info = info
	if uid != 0 && t.opts.Sudo {
		if err := t.setUpSudo(ctx); err != nil {
			return err
		}
	}
	t.info.Elevated = uid == 0 || t.sudo != nil
	return nil
}

func (t *target) setUpSudo(ctx context.Context) error {
	works := func(password string, sudo ...string) (bool, error) {
		t.sudo, t.password = sudo, password
		out, err := t.run(ctx, []string{"true"}, true)
		if errors.Is(err, fs.ErrNotExist) {
			return false, errors.New("sudo is not installed on the target")
		}
		return err == nil && out.ExitCode == 0, err
	}
	if t.opts.AskPassword == nil {
		ok, err := works("", "sudo", "-n", "--")
		if err == nil && !ok {
			err = ErrSudoPassword
		}
		return err
	}
	// -k ignores cached credentials: sudo would not read the password while they
	// last, and leave it on standard input for the command to find. That can
	// still happen when sudoers has NOPASSWD for some commands only.
	if ok, err := works("", "sudo", "-k", "-n", "--"); ok || err != nil {
		return err
	}
	password, err := t.opts.AskPassword(ctx)
	if err != nil {
		return fmt.Errorf("read the sudo password: %w", err)
	}
	ok, err := works(password+"\n", "sudo", "-k", "-S", "-p", "", "--")
	if err == nil && !ok {
		err = errors.New("sudo rejected the password, or does not allow this user")
	}
	return err
}

// parseProbe reads the output of probeScript.
func parseProbe(data []byte) (Info, int, error) {
	fields := strings.SplitN(string(data), "\n", 6)
	if len(fields) < 6 {
		return Info{}, 0, errors.New("unexpected output")
	}
	if fields[0] != "Linux" {
		return Info{}, 0, ErrNotLinux
	}
	uid, err := strconv.Atoi(fields[4])
	if err != nil {
		return Info{}, 0, errors.New("unexpected output")
	}
	return Info{
		Name:   fields[1],
		OS:     parseOSRelease([]byte(fields[5])),
		Kernel: fields[2],
		Arch:   goArch(fields[3]),
	}, uid, nil
}

// goArch turns the machine name of uname into the one Go uses, as documented
// for the output. Names that do not differ are kept.
func goArch(machine string) string {
	switch machine {
	case "x86_64":
		return "amd64"
	case "aarch64":
		return "arm64"
	case "armv6l", "armv7l", "armv8l":
		return "arm"
	case "i386", "i486", "i586", "i686":
		return "386"
	case "loongarch64":
		return "loong64"
	}
	return machine
}

// readFile reads a file by running a command.
func (t *target) readFile(ctx context.Context, name string, privileged bool) ([]byte, error) {
	limit := strconv.Itoa(MaxRead + 1) // one more, so that going over is noticed
	out, err := t.run(ctx, []string{"sh", "-c", readScript, "sh", name, limit}, privileged)
	if err == nil && out.ExitCode == 3 {
		err = errNotRegular
	} else if err == nil {
		err = fileError(out)
	}
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}
	return out.Stdout, nil
}

// readDir lists a directory by running a command.
//
// ponytail: a name that contains a newline becomes several wrong names. They
// cannot leave dir, as a name has no slash. `find -print0` would fix it, but
// findutils is not installed everywhere.
func (t *target) readDir(ctx context.Context, dir string, privileged bool) ([]string, error) {
	// The final slash follows dir when it is a symbolic link.
	out, err := t.run(ctx, []string{"ls", "-1a", "--", strings.TrimSuffix(dir, "/") + "/"}, privileged)
	if err == nil {
		err = fileError(out)
	}
	if err != nil {
		return nil, err
	}
	return strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n"), nil
}

// fileError recognises the system error at the end of a message such as
// "head: cannot open '/x' for reading: Permission denied". The locale is always
// C, and GNU and BusyBox tools use the same wording.
func fileError(out Output) error {
	last := lastLine(out.Stderr)
	switch {
	case out.ExitCode == 0:
		return nil
	case strings.HasSuffix(last, ": Permission denied"):
		return fs.ErrPermission
	case strings.HasSuffix(last, ": No such file or directory"):
		return fs.ErrNotExist
	}
	return fmt.Errorf("exit code %d", out.ExitCode)
}

func lastLine(data []byte) string {
	s := strings.TrimSpace(string(data))
	return s[strings.LastIndexByte(s, '\n')+1:]
}

// ContainerFS supports the runtimes "docker" and "podman". Methods of the result return
// errors.ErrUnsupported for any other.
func (t *target) ContainerFS(runtime, id string) FS {
	copyOut, ok := containerCopy[runtime]
	if !ok {
		return UnsupportedFS{}
	}
	return containerFS{t, copyOut, ContainerListScript(runtime), id}
}

// UnsupportedFS is the file system of a container that cannot be read.
type UnsupportedFS struct{}

func (UnsupportedFS) ReadFile(context.Context, string) ([]byte, error) {
	return nil, fmt.Errorf("read container file: %w", errors.ErrUnsupported)
}

func (UnsupportedFS) Glob(context.Context, string) ([]string, error) {
	return nil, fmt.Errorf("list container files: %w", errors.ErrUnsupported)
}

// containerFS reads files with `docker cp`, which works on images without a shell
// and runs nothing in the container.
type containerFS struct {
	t          *target
	copyOut    []string
	listScript string
	id         string
}

func (c containerFS) ReadFile(ctx context.Context, name string) ([]byte, error) {
	fail := func(err error) ([]byte, error) { return nil, fmt.Errorf("read container file %s: %w", name, err) }
	if !path.IsAbs(name) {
		return fail(errNotAbsolute)
	}
	out, err := c.t.Run(ctx, Command{Args: slices.Concat(c.copyOut, []string{c.id + ":" + name, "-"}), Privileged: true})
	if err == nil {
		err = containerError(out)
	}
	if err != nil {
		return fail(err)
	}
	data, err := firstFile(out.Stdout)
	if err != nil {
		return fail(err)
	}
	return data, nil
}

func (c containerFS) Glob(ctx context.Context, pattern string) ([]string, error) {
	return MatchGlob(pattern, func(dir string) ([]string, error) {
		if !path.IsAbs(dir) {
			return nil, errNotAbsolute
		}
		out, err := c.t.Run(ctx, Command{Args: []string{"sh", "-c", c.listScript, "sh", c.id + ":" + dir}, Privileged: true})
		if err == nil && out.ExitCode == 4 {
			err = errors.ErrUnsupported
		}
		if err == nil {
			err = containerError(out)
		}
		if err != nil {
			return nil, fmt.Errorf("list container directory %s: %w", dir, err)
		}
		// The archive starts with the directory: "conf.d/", "conf.d/a.conf",
		// "conf.d/sub/", "conf.d/sub/b.conf".
		var names []string
		for line := range strings.Lines(string(out.Stdout)) {
			_, name, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "/")
			if name = strings.TrimSuffix(name, "/"); name != "" && !strings.Contains(name, "/") {
				names = append(names, name)
			}
		}
		return names, nil
	})
}

// containerError reads the messages of docker and podman. The exit code is not
// enough: that of the first command of a pipe is lost.
func containerError(out Output) error {
	message := strings.ToLower(string(out.Stderr))
	for _, m := range []string{"could not find the file", "could not be found", "no such container", "no such file"} {
		if strings.Contains(message, m) {
			return fs.ErrNotExist
		}
	}
	if strings.Contains(message, "permission denied") {
		return fs.ErrPermission
	}
	if out.ExitCode != 0 {
		return fmt.Errorf("exit code %d", out.ExitCode)
	}
	return nil
}

// firstFile returns the content of a tar archive of one file. The archive of a
// directory starts with that directory. Names are ignored, nothing is extracted,
// and the size is already limited by that of the archive.
func firstFile(archive []byte) ([]byte, error) {
	r := tar.NewReader(bytes.NewReader(archive))
	header, err := r.Next()
	if err != nil {
		return nil, errors.New("not a tar archive")
	}
	if header.Typeflag != tar.TypeReg {
		return nil, errNotRegular
	}
	return io.ReadAll(io.LimitReader(r, MaxRead))
}

// runProcess runs c, which must have been created with ctx.
func runProcess(ctx context.Context, c *exec.Cmd, stdin string) (Output, error) {
	var stdout, stderr limitedBuffer
	c.Stdout, c.Stderr = &stdout, &stderr
	if stdin != "" {
		c.Stdin = strings.NewReader(stdin)
	}
	c.WaitDelay = time.Second // do not wait for orphans that keep the pipes open

	done := make(chan error, 1)
	go func() { done <- c.Run() }()
	var err error
	select {
	case err = <-done:
	case <-ctx.Done():
		// ctx kills c, but that fails for sudo, which runs as root.
		select {
		case err = <-done:
		case <-time.After(2 * c.WaitDelay):
			return Output{}, ctx.Err()
		}
	}

	if stdout.full || stderr.full {
		return Output{}, ErrTooLarge
	}
	if err != nil {
		// A killed command looks like a failed one, so look at ctx first.
		if ctx.Err() != nil {
			return Output{}, ctx.Err()
		}
		// exec.ErrNotFound does not match fs.ErrNotExist on its own.
		if errors.Is(err, exec.ErrNotFound) {
			return Output{}, fs.ErrNotExist
		}
		var exit *exec.ExitError
		if !errors.As(err, &exit) || !exit.Exited() {
			return Output{}, err
		}
	}
	return Output{
		Stdout:   stdout.buf.Bytes(),
		Stderr:   stderr.buf.Bytes(),
		ExitCode: c.ProcessState.ExitCode(),
	}, nil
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
