package host

import (
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestDestinationIsNotAnOption(t *testing.T) {
	for _, destination := range []string{"", "-oProxyCommand=touch /tmp/x"} {
		if _, err := NewSSH(t.Context(), destination, Options{}); err == nil {
			t.Errorf("%q was accepted", destination)
		}
	}
}

func TestCloseLeavesNothing(t *testing.T) {
	s := connectTest(t, Options{})
	check := func() error {
		return exec.Command("ssh", append(s.args, "-O", "check", "--", s.destination)...).Run()
	}
	if err := check(); err != nil {
		t.Fatalf("no shared connection: %v", err)
	}
	s.Close()
	if err := check(); err == nil {
		t.Error("the shared connection is still open")
	}
	if _, err := os.Stat(s.dir); err == nil {
		t.Error("the control socket directory is still there")
	}
}

func TestSetUpOverSSH(t *testing.T) {
	s := connectTest(t, Options{})
	err := s.setUp(t.Context(), "ssh")
	if runtime.GOOS != "linux" {
		if err == nil {
			t.Error("a target that does not run Linux was accepted")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	local, err := NewLocal(t.Context(), Options{})
	if err != nil {
		t.Fatal(err)
	}
	want := local.Info()
	want.Transport = "ssh"
	if s.Info() != want {
		t.Errorf("got %+v, want %+v", s.Info(), want)
	}
}

// A server may forbid forwarding. Collectors then fall back to files.
func TestDialForbidden(t *testing.T) {
	s := connectTest(t, Options{}, "AllowTcpForwarding no")
	c, err := s.Dial(t.Context(), "127.0.0.1:1")
	if err != nil {
		return
	}
	defer func() { _ = c.Close() }()
	if _, err := io.ReadAll(c); err == nil {
		t.Error("want an error")
	}
}

func FuzzQuote(f *testing.F) {
	for _, s := range []string{"", "a b", `it's`, `\`, `\'`, "$(id)", "`id`", "x\n", "*", "-n", "é", "\xff"} {
		f.Add(s, s)
	}
	f.Fuzz(func(t *testing.T, a, b string) {
		if strings.ContainsRune(a+b, 0) {
			t.Skip("an argument cannot hold a NUL byte")
		}
		out, err := exec.Command("sh", "-c", quote([]string{"printf", `%s\0%s`, a, b})).Output()
		if err != nil || string(out) != a+"\x00"+b {
			t.Errorf("got %q, %v; want %q and %q", out, err, a, b)
		}
	})
}
