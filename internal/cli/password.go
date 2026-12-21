package cli

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/term"
)

// askPassword reads from the terminal itself: standard input may be redirected.
func askPassword(ctx context.Context) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", errors.New("--ask-sudo-password needs a terminal")
	}
	defer func() { _ = tty.Close() }()
	fd := int(tty.Fd())
	state, err := term.GetState(fd)
	if err != nil {
		return "", err
	}
	_, _ = fmt.Fprint(tty, "sudo password on the scanned machine: ")
	defer func() { _, _ = fmt.Fprintln(tty) }()

	type answer struct {
		password []byte
		err      error
	}
	done := make(chan answer, 1)
	go func() {
		p, err := term.ReadPassword(fd)
		done <- answer{p, err}
	}()
	select {
	case a := <-done:
		return string(a.password), a.err
	case <-ctx.Done():
		// ReadPassword is still waiting, and has turned the echo off.
		_ = term.Restore(fd, state)
		return "", ctx.Err()
	}
}
