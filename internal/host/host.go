// Package host is the only door to the machine being scanned.
package host

import (
	"context"
	"errors"
	"fmt"
	"net"
	"path"
	"slices"
	"strings"
)

type FS interface {
	ReadFile(ctx context.Context, path string) ([]byte, error)
	// Glob supports wildcards in the last path element only. See MatchGlob.
	Glob(ctx context.Context, pattern string) ([]string, error)
}

type Host interface {
	FS
	Info() Info
	Run(ctx context.Context, cmd Command) (Output, error)
	// Dial opens a TCP connection as if made from the target. Over SSH, a
	// refused connection may only show as an error of the first Read.
	Dial(ctx context.Context, address string) (net.Conn, error)
	// ContainerFS reads files inside a container without running anything in it.
	ContainerFS(runtime, id string) FS
}

type Info struct {
	Name      string
	OS        string // contents of ID in /etc/os-release
	Kernel    string
	Arch      string
	Transport string // "local" or "ssh"
	Elevated  bool   // privileged commands are available
}

type Command struct {
	Args       []string // argv; never a shell string
	Privileged bool     // use elevation if the user enabled it
}

type Output struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}

// MaxRead limits a file, or one output stream of a command. The target's
// content is untrusted: going over is an error, never a silent truncation.
const MaxRead = 16 << 20

var (
	ErrTooLarge   = errors.New("larger than the size limit")
	ErrNotAllowed = errors.New("command not allowed by policy")
	ErrNotLinux   = errors.New("only Linux machines can be scanned")
)

// MatchGlob gives every Host the same Glob semantics, those of a POSIX shell:
// a leading wildcard does not match dotfiles. An unreadable or missing
// directory is an error, unlike filepath.Glob, so that "nothing there" and
// "could not look" stay distinct.
// readDir returns bare names, in any order.
func MatchGlob(pattern string, readDir func(dir string) ([]string, error)) ([]string, error) {
	dir, last := path.Dir(pattern), path.Base(pattern)
	if strings.ContainsAny(dir, `*?[\`) {
		return nil, fmt.Errorf("glob %s: wildcard outside the last path element", pattern)
	}
	if _, err := path.Match(last, ""); err != nil {
		return nil, fmt.Errorf("glob %s: %w", pattern, err)
	}
	names, err := readDir(dir)
	if err != nil {
		return nil, fmt.Errorf("glob %s: %w", pattern, err)
	}
	var found []string
	for _, name := range names {
		if name == "." || name == ".." || strings.HasPrefix(name, ".") && !strings.HasPrefix(last, ".") {
			continue
		}
		if ok, _ := path.Match(last, name); ok { // pattern checked above
			found = append(found, path.Join(dir, name))
		}
	}
	slices.Sort(found)
	return found, nil
}
