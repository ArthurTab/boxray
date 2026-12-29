// Package collector defines the plugin contract and runs the collectors.
package collector

import (
	"context"
	"errors"
	"time"

	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

type Collector interface {
	Info() Info
	Collect(ctx context.Context, in Input) (Result, error)
}

// Checker is a Collector that also knows what can be wrong with its technology. Its
// checks run once the facts of all collectors are linked, even when it is absent.
type Checker interface {
	Collector
	Checks() []check.Check
}

type Phase int

const (
	// Base collectors describe the machine. Input.Known is empty.
	Base Phase = iota
	// Service collectors inspect programs found by base collectors.
	Service
)

type Info struct {
	Name    string // lowercase, stable: used in flags and in the JSON output
	Summary string // one line, shown by `boxray collectors`
	Phase   Phase
}

type Input struct {
	Host   host.Host
	Known  []fact.Fact   // every fact from the Base phase; read-only
	Sample time.Duration // how long to watch connections; 0 means one snapshot
}

type Result struct {
	Facts       []fact.Fact
	Diagnostics []Diagnostic
}

type Level string

const (
	LevelInfo    Level = "info"
	LevelWarning Level = "warning"
)

type Diagnostic struct {
	Level   Level
	Code    string // stable and machine-readable, e.g. "permission_denied"
	Message string // for humans; no secrets
}

// ErrAbsent means the technology is not on this machine. It is not a failure.
var ErrAbsent = errors.New("not present on this host")

// Merge adds what other found. ErrAbsent of one is not that of both.
func (r Result) Merge(err error, other Result) (Result, error) {
	r.Facts = append(r.Facts, other.Facts...)
	r.Diagnostics = append(r.Diagnostics, other.Diagnostics...)
	if errors.Is(err, ErrAbsent) && len(r.Facts)+len(r.Diagnostics) > 0 {
		err = nil
	}
	return r, err
}
