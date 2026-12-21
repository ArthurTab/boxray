package collector

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
	"time"

	"github.com/ArthurTab/boxray/internal/fact"
)

type Status string

const (
	StatusOK      Status = "ok"
	StatusPartial Status = "partial" // at least one warning
	StatusAbsent  Status = "absent"
	StatusFailed  Status = "failed"
)

// Run is what one collector did.
type Run struct {
	Name        string
	Status      Status
	Duration    time.Duration
	Facts       []fact.Fact // kept per collector: edges must name their source
	Diagnostics []Diagnostic
}

// RunAll runs the Base phase, then the Service phase with the facts of the
// first. The result has one Run per collector, in the order of cs. It returns
// an error only when ctx itself ends: a failing collector never fails the scan.
//
// A collector that ignores ctx, as a slow parser does, is left behind: Go cannot
// kill a goroutine. What it found is lost.
func RunAll(ctx context.Context, in Input, cs []Collector, perCollector time.Duration) ([]Run, error) {
	runs := make([]Run, len(cs))
	in.Known = nil
	for _, phase := range []Phase{Base, Service} {
		var wg sync.WaitGroup
		for i, c := range cs {
			if c.Info().Phase == phase {
				wg.Go(func() { runs[i] = runOne(ctx, in, c, perCollector) })
			}
		}
		wg.Wait()
		if err := ctx.Err(); err != nil {
			return nil, fmt.Errorf("run collectors: %w", err)
		}
		if phase == Base {
			for _, r := range runs {
				in.Known = append(in.Known, r.Facts...)
			}
			// Without spare capacity, an append in one collector cannot
			// write into the slice another one is reading.
			in.Known = slices.Clip(in.Known)
		}
	}
	return runs, nil
}

func runOne(ctx context.Context, in Input, c Collector, limit time.Duration) (r Run) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	r.Name = c.Info().Name
	start := time.Now()
	defer func() { r.Duration = time.Since(start) }()

	res, err := collect(ctx, in, c)
	r.Facts, r.Diagnostics = res.Facts, res.Diagnostics
	isWarning := func(d Diagnostic) bool { return d.Level == LevelWarning }
	// The text of err is never reported, for the same reason as a panic value.
	switch {
	case errors.Is(err, errCrashed):
		r.fail("collector_failed", "the collector crashed")
	case errors.Is(err, ErrAbsent):
		r.Status = StatusAbsent
	case errors.Is(err, context.DeadlineExceeded):
		r.fail("timeout", "the collector ran out of time")
	case errors.Is(err, fs.ErrPermission):
		r.fail("permission_denied", "the collector was denied access to what it needs")
	case err != nil:
		r.fail("collector_failed", "the collector could not read anything usable")
	case slices.ContainsFunc(r.Diagnostics, isWarning):
		r.Status = StatusPartial
	default:
		r.Status = StatusOK
	}
	return r
}

var errCrashed = errors.New("crashed")

// grace is how long a collector may take to return once ctx has ended.
const grace = time.Second

func collect(ctx context.Context, in Input, c Collector) (Result, error) {
	type answer struct {
		res Result
		err error
	}
	done := make(chan answer, 1)
	go func() {
		a := answer{err: errCrashed}
		defer func() {
			// The panic value is dropped: it could quote what was being parsed.
			_ = recover()
			done <- a
		}()
		a.res, a.err = c.Collect(ctx, in)
	}()
	select {
	case a := <-done:
		return a.res, a.err
	case <-ctx.Done():
	}
	select {
	case a := <-done:
		return a.res, a.err
	case <-time.After(grace):
		return Result{}, context.DeadlineExceeded
	}
}

func (r *Run) fail(code, message string) {
	r.Status = StatusFailed
	r.Diagnostics = append(r.Diagnostics, Diagnostic{Level: LevelWarning, Code: code, Message: message})
}
