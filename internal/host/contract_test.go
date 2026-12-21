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
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// runner is a Host whose commands can bypass the policy.
type runner interface {
	Host
	run(ctx context.Context, argv []string, privileged bool) (Output, error)
}

var _, _ runner = (*Local)(nil), (*SSH)(nil)

func TestContract(t *testing.T) {
	t.Run("local", func(t *testing.T) { testContract(t, newLocal(Options{})) })
	t.Run("ssh", func(t *testing.T) { testContract(t, connectTest(t, Options{})) })
}

// testContract holds everything a collector may rely on in both transports.
func testContract(t *testing.T, h runner) {
	t.Run("ReadFile", func(t *testing.T) { testReadFile(t, h) })
	t.Run("PermissionDenied", func(t *testing.T) { testPermissionDenied(t, h) })
	t.Run("Glob", func(t *testing.T) { testGlob(t, h) })
	t.Run("Run", func(t *testing.T) { testRun(t, h) })
	t.Run("Concurrency", func(t *testing.T) { testConcurrency(t, h) })
	t.Run("Dial", func(t *testing.T) { testDial(t, h) })
}

func testReadFile(t *testing.T, h runner) {
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	write(t, at("max"), MaxRead)
	write(t, at("over"), MaxRead+1)
	odd := at("it's a \\ \"$HOME\" `file`\n")
	if err := os.WriteFile(odd, []byte("odd\x00\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(odd, at("link")); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(at("fifo"), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{odd, at("link")} {
		if data, err := h.ReadFile(t.Context(), name); err != nil || string(data) != "odd\x00\n" {
			t.Errorf("%q: got %q, %v", name, data, err)
		}
	}
	if data, err := h.ReadFile(t.Context(), at("max")); err != nil || len(data) != MaxRead {
		t.Errorf("file at the limit: %d bytes, %v", len(data), err)
	}
	if err := os.Symlink("/dev/null", at("device")); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for _, tt := range []struct {
		name string
		ctx  context.Context
		path string
		want error
	}{
		{"over the limit", t.Context(), at("over"), ErrTooLarge},
		{"missing", t.Context(), at("missing"), fs.ErrNotExist},
		{"FIFO", t.Context(), at("fifo"), errNotRegular},
		{"directory", t.Context(), dir, errNotRegular},
		{"link to a device", t.Context(), at("device"), errNotRegular},
		{"relative", t.Context(), "etc/hosts", errNotAbsolute},
		{"cancelled", canceled, at("max"), context.Canceled},
	} {
		if _, err := h.ReadFile(tt.ctx, tt.path); !errors.Is(err, tt.want) {
			t.Errorf("%s: got %v, want %v", tt.name, err, tt.want)
		}
	}
}

func testPermissionDenied(t *testing.T, h runner) {
	if os.Geteuid() == 0 {
		t.Skip("root can read everything")
	}
	dir := t.TempDir()
	file, locked := filepath.Join(dir, "file"), filepath.Join(dir, "locked")
	if err := os.WriteFile(file, nil, 0); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(locked, 0); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{file, filepath.Join(locked, "x")} {
		if _, err := h.ReadFile(t.Context(), name); !errors.Is(err, fs.ErrPermission) {
			t.Errorf("ReadFile %s: %v", name, err)
		}
	}
	if _, err := h.Glob(t.Context(), locked+"/*"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("Glob: %v", err)
	}
	if _, err := h.run(t.Context(), []string{file}, false); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("run a file that is not executable: %v", err)
	}
}

func testGlob(t *testing.T, h runner) {
	dir := t.TempDir()
	for _, name := range []string{"b.conf", "a.conf", ".hidden.conf", "other"} {
		write(t, filepath.Join(dir, name), 0)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		dir, pattern string
		want         []string
	}{
		{dir, "*.conf", []string{"a.conf", "b.conf"}},
		{link, "*.conf", []string{"a.conf", "b.conf"}},
		{dir, ".*.conf", []string{".hidden.conf"}},
		{dir, ".*", []string{".hidden.conf"}},
		{dir, "other", []string{"other"}},
		{dir, "*.none", nil},
		{t.TempDir(), "*", nil},
	} {
		got, err := h.Glob(t.Context(), tt.dir+"/"+tt.pattern)
		for i := range got {
			got[i] = strings.TrimPrefix(got[i], tt.dir+"/")
		}
		if err != nil || !slices.Equal(got, tt.want) {
			t.Errorf("%s/%s: got %q, %v; want %q", tt.dir, tt.pattern, got, err, tt.want)
		}
	}
	if _, err := h.Glob(t.Context(), dir+"/missing/*"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing directory: %v", err)
	}
	for _, pattern := range []string{dir + "/*/x", dir + "/[", dir + "/a["} {
		if _, err := h.Glob(t.Context(), pattern); err == nil {
			t.Errorf("%s: want an error", pattern)
		}
	}
}

func testRun(t *testing.T, h runner) {
	sh := func(ctx context.Context, script string, args ...string) (Output, error) {
		return h.run(ctx, append([]string{"sh", "-c", script, "sh"}, args...), false)
	}

	out, err := sh(t.Context(), `echo "$LC_ALL"; echo oops >&2; exit 3`)
	if err != nil || string(out.Stdout) != "C\n" || string(out.Stderr) != "oops\n" || out.ExitCode != 3 {
		t.Errorf("non-zero exit: %+v, %v", out, err)
	}
	args := []string{"", " a  b ", `it's`, `\`, `a\'b`, `"$HOME"`, "`id`", "$(id)", "x\ny\n", "*", "~", "!!", "é", "-n", ";", "\x01"}
	if out, err := sh(t.Context(), `printf '%s|' "$@"`, args...); err != nil || string(out.Stdout) != strings.Join(args, "|")+"|" {
		t.Errorf("arguments changed on the way: %q, %v", out.Stdout, err)
	}
	if out, err := h.run(t.Context(), []string{"cat"}, false); err != nil || len(out.Stdout) != 0 {
		t.Errorf("standard input is not empty: %q, %v", out.Stdout, err)
	}
	if _, err := h.run(t.Context(), []string{"boxray-no-such-program"}, false); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing program: %v", err)
	}
	if out, err := sh(t.Context(), "head -c 1000000 /dev/zero"); err != nil || len(out.Stdout) != 1000000 {
		t.Errorf("large output: %d bytes, %v", len(out.Stdout), err)
	}
	if _, err := sh(t.Context(), "cat /dev/zero"); !errors.Is(err, ErrTooLarge) {
		t.Errorf("endless output: %v", err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := sh(ctx, "sleep 5"); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("timeout: %v", err)
	}
}

// More commands at once than an SSH server accepts by default.
func testConcurrency(t *testing.T, h runner) {
	var wg sync.WaitGroup
	for i := range 25 {
		wg.Go(func() {
			want := fmt.Sprint(i)
			if out, err := h.run(t.Context(), []string{"echo", want}, false); err != nil || string(out.Stdout) != want+"\n" {
				t.Errorf("command %d: %q, %v", i, out.Stdout, err)
			}
		})
	}
	wg.Wait()
}

func testDial(t *testing.T, h runner) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		buf := make([]byte, 4)
		_, _ = io.ReadFull(c, buf)
		_, _ = c.Write(append(buf, "pong"...))
		_ = c.Close()
	}()
	talk := func() (string, error) {
		c, err := h.Dial(t.Context(), address)
		if err != nil {
			return "", err
		}
		defer func() { _ = c.Close() }()
		if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
			t.Errorf("SetDeadline: %v", err)
		}
		_, _ = c.Write([]byte("ping"))
		data, err := io.ReadAll(c)
		return string(data), err
	}
	if got, err := talk(); err != nil || got != "pingpong" {
		t.Errorf("got %q, %v", got, err)
	}
	for _, bad := range []string{"/var/run/docker.sock", "/tmp/x:1", "8080", ""} {
		if c, err := h.Dial(t.Context(), bad); err == nil {
			_ = c.Close()
			t.Errorf("%q was dialled", bad)
		}
	}
	_ = l.Close()
	if got, err := talk(); err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("closed port: got %q, %v", got, err)
	}
}

// connectTest starts an unprivileged sshd on the loopback interface, and
// connects to it without reading the configuration of the person running tests.
func connectTest(t *testing.T, opts Options, serverConfig ...string) *SSH {
	t.Helper()
	sshd := "/usr/sbin/sshd" // it must be started with an absolute path
	if _, err := os.Stat(sshd); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("sshd is required in CI")
		}
		t.Skip("sshd is not installed")
	}
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	at := func(name string) string { return filepath.Join(dir, name) }
	for _, key := range []string{"hostkey", "userkey"} {
		if out, err := exec.Command("ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", at(key)).CombinedOutput(); err != nil {
			t.Fatalf("ssh-keygen: %v: %s", err, out)
		}
	}
	hostKey, err := os.ReadFile(at("hostkey.pub"))
	if err != nil {
		t.Fatal(err)
	}
	// A port that was free a moment ago: sshd cannot pick one and tell.
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	address := l.Addr().String()
	_ = l.Close()
	_, port, _ := net.SplitHostPort(address)

	files := map[string]string{
		"sshd_config": strings.Join(append(serverConfig,
			"ListenAddress "+address, "HostKey "+at("hostkey"), "AuthorizedKeysFile "+at("userkey.pub"),
			"PidFile none", "StrictModes no", "UsePAM no", "PasswordAuthentication no", "KbdInteractiveAuthentication no",
		), "\n") + "\n",
		"known_hosts": "[127.0.0.1]:" + port + " " + string(hostKey),
		// The last lines are settings that must not disturb a scan.
		"ssh_config": strings.Join([]string{
			"Host testhost", "HostName 127.0.0.1", "Port " + port, "User " + me.Username,
			"IdentityFile " + at("userkey"), "IdentitiesOnly yes",
			"UserKnownHostsFile " + at("known_hosts"), "StrictHostKeyChecking yes",
			"RemoteCommand echo wrong", "RequestTTY force", "ControlMaster auto", "ControlPath " + at("wrong"),
		}, "\n") + "\n",
	}
	for name, content := range files {
		if err := os.WriteFile(at(name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	var log strings.Builder
	server := exec.Command(sshd, "-D", "-e", "-f", at("sshd_config"))
	server.Stderr = &log
	if err := server.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = server.Process.Kill()
		_ = server.Wait()
		if t.Failed() {
			t.Logf("sshd: %s", log.String())
		}
	})
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
		c, err := net.Dial("tcp", address)
		if err == nil {
			_ = c.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sshd does not listen: %v", err)
		}
	}

	opts.Stderr = t.Output()
	s, err := connect(t.Context(), "testhost", opts, "-F", at("ssh_config"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}
