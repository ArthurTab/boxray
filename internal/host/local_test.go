package host

import (
	"archive/tar"
	"bytes"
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
	if err := CheckPolicy([]string{"docker", "--host", "unix:///var/run/docker.sock", "cp", "-L", id + ":/a b", "-"}); err != nil {
		t.Error(err)
	}
	for _, argv := range [][]string{
		nil,
		{"tailscale", "serve", "3000"},
		{"tailscale", "serve", "reset"},
		{"tailscale", "status", "--json"},
		{"podman", "--remote=false", "cp", id + ":/x", "/tmp/y"},
		{"podman", "--remote=false", "cp", "-", id + ":/x"},
		{"sh", "-c", ContainerListScript("docker"), "sh", "x:/etc"},
		{"sh", "-c", ContainerListScript("other"), "sh", id + ":/etc"},
		{"docker", "--host", "unix:///var/run/docker.sock", "cp", "-L", "-", id + ":/x"},
		{"docker", "--host", "unix:///var/run/docker.sock", "cp", "-L", id + ":/x", "/tmp/y"},
		{"docker", "--host", "unix:///var/run/docker.sock", "cp", "-L", id + ":x", "-"},
		{"docker", "--host", "unix:///var/run/docker.sock", "cp", "-L", "/etc:/x", "-"},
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

// procfs only exists on Linux; elsewhere the contract tests cover /dev.
func TestReadFileRefusesProc(t *testing.T) {
	if _, err := os.Stat("/proc/version"); err != nil {
		t.Skip("no /proc")
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink("/proc/version", link); err != nil {
		t.Fatal(err)
	}
	l := newLocal(Options{})
	if _, err := l.ReadFile(t.Context(), link); !errors.Is(err, errNotRegular) {
		t.Errorf("read directly: %v", err)
	}
	if _, err := l.readFile(t.Context(), link, false); !errors.Is(err, errNotRegular) {
		t.Errorf("read by a command: %v", err)
	}
}

func TestContainerFS(t *testing.T) {
	archive := func(headers ...tar.Header) string {
		var buf bytes.Buffer
		w := tar.NewWriter(&buf)
		for _, h := range headers {
			h.Size = int64(len(h.Linkname))
			content := h.Linkname
			h.Linkname = ""
			if err := w.WriteHeader(&h); err != nil {
				t.Fatal(err)
			}
			_, _ = w.Write([]byte(content))
		}
		_ = w.Close()
		return buf.String()
	}
	file := tar.Header{Name: "../../x", Typeflag: tar.TypeReg, Linkname: "content"} // content travels in Linkname
	for _, tt := range []struct {
		name string
		out  Output
		want error
	}{
		{"file", Output{Stdout: []byte(archive(file))}, nil},
		{"directory", Output{Stdout: []byte(archive(tar.Header{Name: "d/", Typeflag: tar.TypeDir}, file))}, errNotRegular},
		{"missing", Output{ExitCode: 1, Stderr: []byte("Error response from daemon: Could not find the file /x in container y")}, fs.ErrNotExist},
		{"denied", Output{ExitCode: 1, Stderr: []byte("permission denied while trying to connect to the Docker daemon socket")}, fs.ErrPermission},
	} {
		h := &target{exec: func(context.Context, []string, string) (Output, error) { return tt.out, nil }}
		data, err := h.ContainerFS("docker", strings.Repeat("a", 64)).ReadFile(t.Context(), "/x")
		if !errors.Is(err, tt.want) || tt.want == nil && string(data) != "content" {
			t.Errorf("%s: %q, %v", tt.name, data, err)
		}
	}
	names := func(out Output) ([]string, error) {
		h := &target{exec: func(context.Context, []string, string) (Output, error) { return out, nil }}
		return h.ContainerFS("podman", strings.Repeat("a", 64)).Glob(t.Context(), "/etc/x/*")
	}
	if got, err := names(Output{Stdout: []byte("x/\nx/a.conf\nx/sub/\nx/sub/b.conf\nx/.hidden\n")}); err != nil || !slices.Equal(got, []string{"/etc/x/a.conf", "/etc/x/sub"}) {
		t.Errorf("glob: %q, %v", got, err)
	}
	// The exit code is that of tar, which accepts an empty archive.
	if _, err := names(Output{Stderr: []byte("Could not find the file /etc/x in container y")}); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("glob in a missing directory: %v", err)
	}
	if _, err := names(Output{ExitCode: 4}); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("glob without tar: %v", err)
	}
	if _, err := (&target{}).ContainerFS("other", "x").ReadFile(t.Context(), "/x"); !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("other runtime: %v", err)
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
