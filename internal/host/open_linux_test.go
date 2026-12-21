package host

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// checkPath would refuse this path; openRegular must not depend on it.
func TestOpenRegularRefusesKernelFiles(t *testing.T) {
	if f, err := openRegular("/proc/version"); !errors.Is(err, errNotRegular) {
		t.Errorf("got %v, %v", f, err)
	}
	// Through a magic link, which looks like a path outside /proc.
	name := filepath.Join(t.TempDir(), "x")
	if err := os.WriteFile(name, []byte("content"), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := openRegular("/proc/" + strconv.Itoa(os.Getpid()) + "/root" + name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if data, err := readRegular(f); err != nil || string(data) != "content" {
		t.Errorf("got %q, %v", data, err)
	}
}
