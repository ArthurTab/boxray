// Package store keeps the scans of the machines that the user saved: one directory
// for each machine, with its settings and one file for each scan.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

const (
	// MaxScan is the size of the largest result that is read. It is also in
	// frontend/src/stores/scan.ts.
	MaxScan = 64 << 20

	settings = "machine.json"
	// timeLayout names the files of scans. Without ":", which some systems refuse.
	timeLayout = "2006-01-02T15-04-05Z"
)

// ErrNotScan is wrapped by what Check returns.
var ErrNotScan = errors.New("not a result of boxray scan")

// validName is lowercase only: macOS takes "Pi" and "pi" for the same directory.
var validName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,62}$`)

// ValidName tells whether a machine can have this name. It is safe as a path element.
func ValidName(name string) bool { return validName.MatchString(name) }

// Machine is what boxray remembers to scan a machine again. It holds no secret:
// keys and passwords stay with ssh and sudo.
type Machine struct {
	Name  string `json:"-"`
	Host  string `json:"host,omitempty"`  // as given to --host
	Local bool   `json:"local,omitempty"` // the machine where boxray runs
	Sudo  bool   `json:"sudo,omitempty"`
}

// Address is where the machine is, for people.
func (m Machine) Address() string {
	if m.Local {
		return "this machine"
	}
	return m.Host
}

// Store is a directory of saved machines. It may not exist yet.
type Store struct{ dir string }

// Open finds the directory of the current user, without creating it. It is the same
// on Linux and macOS, as for most command line tools.
func Open() (*Store, error) {
	// The specification says to ignore a relative path.
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return At(filepath.Join(dir, "boxray")), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("find where to keep scans: %w", err)
	}
	return At(filepath.Join(home, ".local", "share", "boxray")), nil
}

// At uses dir as the store.
func At(dir string) *Store { return &Store{dir} }

// Machines lists what is saved, sorted by name.
func (s *Store) Machines() ([]Machine, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var machines []Machine
	for _, e := range entries {
		m, err := s.Machine(e.Name())
		if errors.Is(err, fs.ErrNotExist) {
			continue // not ours, or a first scan that is still running
		}
		if err != nil {
			return nil, err
		}
		machines = append(machines, m)
	}
	return machines, nil
}

// Machine returns one machine. The error wraps fs.ErrNotExist if it is not saved.
func (s *Store) Machine(name string) (Machine, error) {
	m := Machine{Name: name}
	if !ValidName(name) {
		return m, fmt.Errorf("machine %q: %w", name, fs.ErrNotExist)
	}
	data, err := os.ReadFile(filepath.Join(s.dir, name, settings))
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
		return m, fmt.Errorf("machine %q: %w", name, fs.ErrNotExist)
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, fmt.Errorf("read the settings of %q: %w", name, err)
	}
	return m, nil
}

// Remove forgets a machine and deletes its scans.
func (s *Store) Remove(name string) error {
	if _, err := s.Machine(name); err != nil {
		return err
	}
	dir := filepath.Join(s.dir, name)
	if err := checkOwner(dir, os.Geteuid()); err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

// Scans lists when a machine was scanned, the latest first.
func (s *Store) Scans(name string) ([]time.Time, error) {
	if _, err := s.Machine(name); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(filepath.Join(s.dir, name))
	if err != nil {
		return nil, err
	}
	var scans []time.Time
	for _, e := range entries {
		id, isJSON := strings.CutSuffix(e.Name(), ".json")
		if at, err := ParseID(id); isJSON && err == nil {
			scans = append(scans, at)
		}
	}
	slices.SortFunc(scans, func(a, b time.Time) int { return b.Compare(a) })
	return scans, nil
}

// ID names a scan of a machine by when it started.
func ID(at time.Time) string { return at.UTC().Format(timeLayout) }

// ParseID is the opposite of ID.
func ParseID(id string) (time.Time, error) { return time.Parse(timeLayout, id) }

// ReadScan returns the JSON of one scan.
func (s *Store) ReadScan(name string, at time.Time) ([]byte, error) {
	if _, err := s.Machine(name); err != nil {
		return nil, err
	}
	return os.ReadFile(s.path(name, at))
}

func (s *Store) path(name string, at time.Time) string {
	return filepath.Join(s.dir, name, ID(at)+".json")
}

// Create starts a scan of m. Nothing is listed before Commit, which saves the
// settings of m too: a machine that could never be scanned leaves no trace.
func (s *Store) Create(m Machine, at time.Time) (*ScanFile, error) {
	if !ValidName(m.Name) {
		return nil, fmt.Errorf("%q cannot be the name of a machine", m.Name)
	}
	dir := filepath.Join(s.dir, m.Name)
	if err := checkOwner(dir, os.Geteuid()); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := Create(s.path(m.Name, at))
	if err != nil {
		return nil, err
	}
	return &ScanFile{f, s, m}, nil
}

// checkOwner refuses to change dir, the directory of a machine, or the store above
// it if they belong to someone else. What does not exist yet is fine.
//
// For root, that goes for the whole path, and for links: whoever can change a part
// of it could lead what root writes or deletes elsewhere. With the HOME of a user,
// as sudo may leave it, root would also create files that this user cannot read.
func checkOwner(dir string, uid int) error {
	store := filepath.Dir(dir)
	for d := dir; ; d = filepath.Dir(d) {
		stat := os.Stat
		if uid == 0 {
			stat = os.Lstat
		}
		st, err := stat(d)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err == nil {
			sys, ok := st.Sys().(*syscall.Stat_t)
			if !ok || int(sys.Uid) != uid {
				return fmt.Errorf("%s belongs to another user", d)
			}
			link := st.Mode()&fs.ModeSymlink != 0
			if link && (d == dir || d == store) {
				return fmt.Errorf("%s is a link, which root does not follow", d)
			}
			if uid == 0 && !link && st.Mode().Perm()&0o022 != 0 && st.Mode()&fs.ModeSticky == 0 {
				return fmt.Errorf("others can write in %s", d)
			}
		}
		if d == filepath.Dir(d) || uid != 0 && d == store {
			return nil
		}
	}
}

// ScanFile is a scan that is being written.
type ScanFile struct {
	*File
	store   *Store
	machine Machine
}

// Path is where the scan will be.
func (f *ScanFile) Path() string { return f.path }

// Commit saves the scan and its machine.
func (f *ScanFile) Commit() error {
	// Another scan or import may have saved this name since this one started.
	now, err := f.store.Machine(f.machine.Name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if known := now.Host != "" || now.Local; known {
		if f.machine.Host == "" && !f.machine.Local { // an import
			f.machine = now
		} else if f.machine.Host != now.Host || f.machine.Local != now.Local {
			return fmt.Errorf("%q was saved as another machine meanwhile, %s", now.Name, now.Address())
		}
	}
	data, err := json.Marshal(f.machine)
	if err != nil {
		return err
	}
	s, err := Create(filepath.Join(filepath.Dir(f.path), settings))
	if err != nil {
		return err
	}
	defer s.Discard()
	if _, err := s.Write(data); err != nil {
		return err
	}
	return errors.Join(s.Commit(), f.File.Commit())
}

// Discard leaves nothing behind. It does nothing after Commit.
func (f *ScanFile) Discard() {
	f.File.Discard()
	_ = os.Remove(filepath.Dir(f.path)) // only works on an empty directory
}

// Import saves a result that was made elsewhere, and returns when it was scanned.
// A new machine has no address: it can be given with a later scan.
func (s *Store) Import(name string, data []byte) (time.Time, error) {
	if err := Check(data); err != nil {
		return time.Time{}, err
	}
	var result struct {
		Scan struct {
			StartedAt time.Time `json:"started_at"`
		} `json:"scan"`
	}
	at := &result.Scan.StartedAt
	if json.Unmarshal(data, &result) != nil || at.Year() < 1970 || at.Year() > 9999 {
		return time.Time{}, fmt.Errorf("%w: it does not say when it was made", ErrNotScan)
	}
	m, err := s.Machine(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return time.Time{}, err
	}
	f, err := s.Create(m, *at)
	if err != nil {
		return time.Time{}, err
	}
	defer f.Discard()
	if _, err := f.Write(data); err != nil {
		return time.Time{}, err
	}
	return *at, f.Commit()
}

// Check looks just enough to refuse the wrong file before a browser has to.
func Check(data []byte) error {
	var result struct {
		Version string `json:"schema_version"`
	}
	if json.Unmarshal(data, &result) != nil || result.Version == "" {
		return ErrNotScan
	}
	if !strings.HasPrefix(result.Version, "1.") {
		return fmt.Errorf("%w that this boxray can read: it has the format %q, not 1", ErrNotScan, result.Version)
	}
	return nil
}
