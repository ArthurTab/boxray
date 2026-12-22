package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const scan = `{"schema_version":"1.5","scan":{"started_at":"2026-12-20T18:00:00Z"},"nodes":[]}`

func save(t *testing.T, s *Store, m Machine, at time.Time) {
	t.Helper()
	f, err := s.Create(m, at)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Discard()
	if _, err := f.WriteString(scan); err != nil {
		t.Fatal(err)
	}
	if err := f.Commit(); err != nil {
		t.Fatal(err)
	}
}

func TestStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "a", "boxray")
	s := At(dir)
	if machines, err := s.Machines(); err != nil || len(machines) != 0 {
		t.Fatalf("before the first scan: %v, %v", machines, err)
	}
	pi := Machine{Name: "pi", Host: "user@pi", Sudo: true}
	day := time.Date(2026, 12, 22, 9, 30, 0, 0, time.UTC)
	save(t, s, pi, day)
	save(t, s, pi, day.Add(24*time.Hour))
	if at, err := s.Import("other", []byte(scan)); err != nil || ID(at) != "2026-12-20T18-00-00Z" {
		t.Errorf("import: %v, %v", at, err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".DS_Store"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	machines, err := s.Machines()
	if want := []Machine{{Name: "other"}, pi}; err != nil || !slices.Equal(machines, want) {
		t.Errorf("got %+v, %v", machines, err)
	}
	scans, err := s.Scans("pi")
	if want := []time.Time{day.Add(24 * time.Hour), day}; err != nil || !slices.Equal(scans, want) {
		t.Errorf("got %v, %v", scans, err)
	}
	if data, err := s.ReadScan("pi", day); err != nil || string(data) != scan {
		t.Errorf("got %s, %v", data, err)
	}
	// An import keeps the address that is known.
	if _, err := s.Import("pi", []byte(scan)); err != nil {
		t.Error(err)
	}
	if m, err := s.Machine("pi"); err != nil || m != pi {
		t.Errorf("got %+v, %v", m, err)
	}

	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, _ error) error {
		if info, _ := d.Info(); info.Mode().Perm()&0o077 != 0 {
			t.Errorf("%s: others can read it: %v", path, info.Mode())
		}
		return nil
	})

	if err := s.Remove("pi"); err != nil {
		t.Error(err)
	}
	if _, err := s.Machine("pi"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("after Remove: %v", err)
	}
}

func TestCheckOwner(t *testing.T) {
	const other = 12345
	dir := t.TempDir()
	mine := filepath.Join(dir, "boxray", "pi")
	if err := os.MkdirAll(mine, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "boxray"), link); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		dir string
		uid int
		ok  bool
	}{
		{mine, os.Getuid(), true},
		{filepath.Join(link, "pi"), os.Getuid(), true}, // the user may put it on another disk
		{mine, other, false},
		{"/usr/missing/boxray/pi", 0, true},
		{"/tmp/missing/boxray/pi", 0, true}, // only sticky directories may be shared
	} {
		if err := checkOwner(tt.dir, tt.uid); (err == nil) != tt.ok {
			t.Errorf("%s for %d: %v", tt.dir, tt.uid, err)
		}
	}
	if os.Getuid() != 0 {
		// Root must not write below what a user controls, even if nothing is there yet.
		if err := checkOwner(filepath.Join(dir, "missing", "pi"), 0); err == nil {
			t.Error("root would write in the directory of a user")
		}
	}
}

func TestNameTakenMeanwhile(t *testing.T) {
	s := At(t.TempDir())
	slow, err := s.Create(Machine{Name: "pi", Host: "a"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	defer slow.Discard()
	imported, err := s.Create(Machine{Name: "pi"}, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	defer imported.Discard()
	save(t, s, Machine{Name: "pi", Host: "b"}, time.Now().Add(2*time.Hour))
	if err := slow.Commit(); err == nil {
		t.Error("two machines under one name")
	}
	if err := imported.Commit(); err != nil {
		t.Error(err)
	}
	if m, err := s.Machine("pi"); err != nil || m.Host != "b" {
		t.Errorf("got %+v, %v", m, err)
	}
}

func TestDiscardLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	f, err := At(dir).Create(Machine{Name: "pi"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if machines, err := At(dir).Machines(); err != nil || len(machines) != 0 {
		t.Errorf("a scan that runs is listed: %v, %v", machines, err)
	}
	f.Discard()
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestNames(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside")
	s := At(filepath.Join(filepath.Dir(outside), "boxray"))
	save(t, At(filepath.Dir(outside)), Machine{Name: "outside"}, time.Now())
	for _, name := range []string{"", ".", "..", "../outside", "a/b", "Pi", "-", "-o", ".hidden", "a\n", "a b"} {
		if ValidName(name) {
			t.Errorf("%q is valid", name)
		}
		if _, err := s.Create(Machine{Name: name}, time.Now()); err == nil {
			t.Errorf("%q: created", name)
		}
		if err := s.Remove(name); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%q: %v", name, err)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error(err)
	}
}

func TestImportRefuses(t *testing.T) {
	dir := t.TempDir()
	for _, data := range []string{
		`?`, `{}`, `{"schema_version":"2.0"}`, `{"schema_version":"1.0"}`,
		`{"schema_version":"1.0","scan":{"started_at":"../../x"}}`,
	} {
		if _, err := At(dir).Import("pi", []byte(data)); !errors.Is(err, ErrNotScan) {
			t.Errorf("%s: %v", data, err)
		}
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("left behind: %v", entries)
	}
}

func TestOpen(t *testing.T) {
	t.Setenv("HOME", "/home/a")
	for env, want := range map[string]string{
		"": "/home/a/.local/share/boxray", "relative": "/home/a/.local/share/boxray", "/data": "/data/boxray",
	} {
		t.Setenv("XDG_DATA_HOME", env)
		if s, err := Open(); err != nil || s.dir != want {
			t.Errorf("%q: got %+v, %v", env, s, err)
		}
	}
}
