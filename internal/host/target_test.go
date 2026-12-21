package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeSudo behaves like sudo for a user who must type "BOXRAY_TEST_SECRET", or
// nothing when NOPASSWD exists. It opens what is under a locked directory.
const fakeSudo = `#!/bin/sh
here=$(dirname "$0")
stdin=
while [ "$1" != -- ]; do
	case $1 in -S) stdin=1 ;; -p) shift ;; -k|-n) ;; *) exit 9 ;; esac
	shift
done
shift
if [ ! -e "$here/NOPASSWD" ]; then
	[ -n "$stdin" ] || { echo "sudo: a password is required" >&2; exit 1; }
	read -r password
	[ "$password" = BOXRAY_TEST_SECRET ] || { echo "sudo: 1 incorrect password attempt" >&2; exit 1; }
fi
command -v "$1" >/dev/null || { echo "sudo: $1: command not found" >&2; exit 1; }
chmod 700 "$here/locked"
"$@"
code=$?
chmod 0 "$here/locked"
exit $code
`

func sudoTarget(t *testing.T, opts Options, noPassword bool) (*Local, string) {
	t.Helper()
	if os.Geteuid() == 0 {
		t.Skip("root does not use sudo")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "sudo"), []byte(fakeSudo), 0o700); err != nil {
		t.Fatal(err)
	}
	if noPassword {
		write(t, filepath.Join(dir, "NOPASSWD"), 0)
	}
	locked := filepath.Join(dir, "locked")
	if err := os.Mkdir(locked, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(locked, "file"), []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	return newLocal(opts), locked
}

func TestSudo(t *testing.T) {
	answer := func(s string) func(context.Context) (string, error) {
		return func(context.Context) (string, error) { return s, nil }
	}
	for _, tt := range []struct {
		name       string
		ask        func(context.Context) (string, error)
		noPassword bool
		ok         bool
	}{
		{"no password needed", nil, true, true},
		{"password needed, not given", nil, false, false},
		{"password", answer("BOXRAY_TEST_SECRET"), false, true},
		{"wrong password", answer("wrong"), false, false},
		{"password given but not needed", func(context.Context) (string, error) {
			t.Error("asked for a password that sudo does not need")
			return "", nil
		}, true, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var log strings.Builder
			l, locked := sudoTarget(t, Options{
				Sudo: true, AskPassword: tt.ask,
				Log: func(argv []string) { fmt.Fprintln(&log, argv) },
			}, tt.noPassword)

			err := l.setUpSudo(t.Context())
			if (err == nil) != tt.ok {
				t.Fatalf("setUpSudo: %v", err)
			}
			if tt.ask == nil && !tt.ok && !errors.Is(err, ErrSudoPassword) {
				t.Errorf("got %v", err)
			}
			if err != nil {
				return
			}
			if data, err := l.ReadFile(t.Context(), locked+"/file"); err != nil || string(data) != "content" {
				t.Errorf("ReadFile: %q, %v", data, err)
			}
			if got, err := l.Glob(t.Context(), locked+"/*"); err != nil || len(got) != 1 {
				t.Errorf("Glob: %v, %v", got, err)
			}
			if _, err := l.ReadFile(t.Context(), locked+"/none"); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("missing file: %v", err)
			}
			if _, err := l.run(t.Context(), []string{"boxray-no-such-program"}, true); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("missing program: %v", err)
			}
			// The password is for sudo, not for the command.
			if out, err := l.run(t.Context(), []string{"cat"}, true); err != nil || len(out.Stdout) != 0 {
				t.Errorf("the command read %q, %v", out.Stdout, err)
			}
			if strings.Contains(log.String(), "BOXRAY_TEST_SECRET") {
				t.Error("the password was logged")
			}
		})
	}
}

func TestNotElevatedByDefault(t *testing.T) {
	l, locked := sudoTarget(t, Options{}, true)
	if _, err := l.ReadFile(t.Context(), locked+"/file"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("ReadFile: %v", err)
	}
	if out, err := l.run(t.Context(), []string{"cat", locked + "/file"}, true); err != nil || out.ExitCode == 0 {
		t.Errorf("a privileged command was elevated: %+v, %v", out, err)
	}
}

func TestParseProbe(t *testing.T) {
	info, uid, err := parseProbe([]byte("Linux\npi\n6.12.0\naarch64\n1000\nNAME=x\nID=debian\n"))
	if want := (Info{Name: "pi", OS: "debian", Kernel: "6.12.0", Arch: "arm64"}); err != nil || uid != 1000 || info != want {
		t.Errorf("got %+v, %d, %v", info, uid, err)
	}
	if _, _, err := parseProbe([]byte("Darwin\nmac\n25\narm64\n501\n")); !errors.Is(err, ErrNotLinux) {
		t.Errorf("not Linux: %v", err)
	}
	for _, in := range []string{"", "Linux\npi\n", "Linux\npi\n6\nx86_64\nroot\n"} {
		if _, _, err := parseProbe([]byte(in)); err == nil {
			t.Errorf("%q was accepted", in)
		}
	}
}

func TestProbeScriptHasNewline(t *testing.T) {
	if !strings.Contains(probeScript, "\n") {
		t.Error("see the comment of probeScript")
	}
}

func FuzzParseProbe(f *testing.F) {
	f.Add([]byte("Linux\npi\n6.12.0\naarch64\n1000\nID=debian\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _, _ = parseProbe(data) })
}
