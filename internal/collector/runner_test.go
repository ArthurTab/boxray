package collector

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"github.com/ArthurTab/boxray/internal/fact"
)

const secret = "BOXRAY_TEST_SECRET"

type fake struct {
	name    string
	phase   Phase
	collect func(context.Context, Input) (Result, error)
}

func (f fake) Info() Info { return Info{Name: f.name, Phase: f.phase} }
func (f fake) Collect(ctx context.Context, in Input) (Result, error) {
	return f.collect(ctx, in)
}

func returns(res Result, err error) func(context.Context, Input) (Result, error) {
	return func(context.Context, Input) (Result, error) { return res, err }
}

func TestStatus(t *testing.T) {
	diag := func(l Level) Result {
		return Result{Facts: []fact.Fact{fact.Process{PID: 1}}, Diagnostics: []Diagnostic{{Level: l, Code: "parse_error"}}}
	}
	tests := []struct {
		name    string
		collect func(context.Context, Input) (Result, error)
		status  Status
		code    string // of the last diagnostic
	}{
		{"ok", returns(Result{}, nil), StatusOK, ""},
		{"info", returns(diag(LevelInfo), nil), StatusOK, "parse_error"},
		{"warning", returns(diag(LevelWarning), nil), StatusPartial, "parse_error"},
		{"absent", returns(Result{}, fmt.Errorf("look: %w", ErrAbsent)), StatusAbsent, ""},
		{"error", returns(diag(LevelInfo), errors.New(secret)), StatusFailed, "collector_failed"},
		{"permission", returns(Result{}, fmt.Errorf("%s: %w", secret, fs.ErrPermission)), StatusFailed, "permission_denied"},
		{"panic", func(context.Context, Input) (Result, error) { panic(secret) }, StatusFailed, "collector_failed"},
		{"timeout", func(ctx context.Context, _ Input) (Result, error) {
			<-ctx.Done()
			return diag(LevelInfo), ctx.Err()
		}, StatusFailed, "timeout"},
		{"endless", func(context.Context, Input) (Result, error) { select {} }, StatusFailed, "timeout"},
	}
	var cs []Collector
	for _, tt := range tests {
		cs = append(cs, fake{tt.name, Base, tt.collect})
	}
	// All together: one that crashes must not affect its neighbours.
	runs, err := RunAll(t.Context(), Input{}, cs, 50*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	for i, tt := range tests {
		r := runs[i]
		code := ""
		if n := len(r.Diagnostics); n > 0 {
			code = r.Diagnostics[n-1].Code
		}
		if r.Name != tt.name || r.Status != tt.status || code != tt.code {
			t.Errorf("%s: got %s, status %s, code %q", tt.name, r.Name, r.Status, code)
		}
	}
	for _, i := range []int{4, 7} {
		if len(runs[i].Facts) != 1 {
			t.Errorf("%s: the facts found before the failure were lost", runs[i].Name)
		}
	}
	if strings.Contains(fmt.Sprintf("%+v", runs), secret) {
		t.Error("error or panic text reached the result")
	}
}

func TestPhases(t *testing.T) {
	base := func(pid int) fake {
		return fake{"base", Base, func(_ context.Context, in Input) (Result, error) {
			if len(in.Known) != 0 {
				t.Error("a base collector received facts")
			}
			return Result{Facts: []fact.Fact{fact.Process{PID: pid}}}, nil
		}}
	}
	service := fake{"service", Service, func(_ context.Context, in Input) (Result, error) {
		// Under -race, this append also checks that Known is not shared.
		return Result{Facts: append(in.Known, fact.Process{PID: 3})}, nil
	}}
	runs, err := RunAll(t.Context(), Input{}, []Collector{service, base(1), service, base(2)}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{0, 2} {
		if got := fmt.Sprint(runs[i].Facts); got != fmt.Sprint([]fact.Fact{fact.Process{PID: 1}, fact.Process{PID: 2}, fact.Process{PID: 3}}) {
			t.Errorf("service collector %d saw %s", i, got)
		}
	}
}

func TestCancelledScan(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	c := fake{"c", Base, func(context.Context, Input) (Result, error) { cancel(); return Result{}, nil }}
	if _, err := RunAll(ctx, Input{}, []Collector{c}, time.Second); !errors.Is(err, context.Canceled) {
		t.Errorf("got %v", err)
	}
}
