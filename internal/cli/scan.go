package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collectors"
	"github.com/ArthurTab/boxray/internal/host"
	"github.com/ArthurTab/boxray/internal/report"
)

// collectorTimeout stops one stuck command from holding the whole scan.
const collectorTimeout = 60 * time.Second

type options struct {
	output  string // "" and "-" mean stdout
	host    string // "" means this machine
	timeout time.Duration
	strict  bool
}

func parseScan(args []string, stderr io.Writer) (options, error) {
	var o options
	fs := flag.NewFlagSet("boxray scan", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.StringVar(&o.output, "output", "", "write the JSON to this `path`; stdout without it, or with -")
	fs.StringVar(&o.output, "o", "", "short for --output `path`")
	fs.Func("host", "scan this `destination` over SSH instead of this machine (not available yet)", func(s string) error {
		// An empty value, say from an unset variable, must not silently scan
		// this machine. A leading "-" would be read as an option by ssh.
		if s == "" || strings.HasPrefix(s, "-") {
			return errors.New("not a destination")
		}
		o.host = s
		return nil
	})
	fs.DurationVar(&o.timeout, "timeout", 0, "limit for the whole scan, e.g. 2m; 0 means none")
	fs.BoolVar(&o.strict, "strict", false, "exit with code 3 if any collector was partial or failed")

	err := fs.Parse(args) // reports its own errors to stderr
	if err != nil {
		return o, err
	}
	if fs.NArg() > 0 {
		err = fmt.Errorf("unexpected argument %q", fs.Arg(0))
	} else if o.timeout < 0 {
		err = errors.New("--timeout cannot be negative")
	}
	if err != nil {
		logf(stderr, "%v", err)
	}
	return o, err
}

func runScan(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	o, err := parseScan(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return exitUsage
	}
	if o.host != "" {
		logf(stderr, "--host: SSH scanning is not available yet")
		return exitNoResult
	}
	h, err := host.NewLocal(ctx)
	if errors.Is(err, host.ErrNotLinux) {
		logf(stderr, "%v; use --host <destination> to scan a Linux machine over SSH", err)
		return exitNoResult
	}
	if err != nil {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	return scan(ctx, o, h, collectors.All(), stdout, stderr)
}

func scan(ctx context.Context, o options, h host.Host, cs []collector.Collector, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	if o.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.timeout)
		defer cancel()
	}

	w, commit, where := stdout, func() error { return nil }, "stdout"
	if o.output != "" && o.output != "-" {
		f, err := createOutput(o.output)
		if err != nil {
			return fail(fmt.Errorf("open output: %w", err))
		}
		defer f.discard()
		w, commit, where = f, f.commit, o.output
	}

	start := time.Now()
	runs, err := collector.RunAll(ctx, collector.Input{Host: h}, cs, collectorTimeout)
	if err != nil {
		return fail(err)
	}
	r := buildReport(h.Info(), runs)
	r.Scan.StartedAt = start.Truncate(time.Second)
	r.Scan.DurationMS = time.Since(start).Milliseconds()
	if err := report.Write(w, r); err != nil {
		return fail(fmt.Errorf("write output: %w", err))
	}
	if err := commit(); err != nil {
		return fail(fmt.Errorf("write output: %w", err))
	}

	warnings, incomplete := 0, false
	for _, d := range r.Diagnostics {
		if d.Level == string(collector.LevelWarning) {
			warnings++
		}
	}
	for _, run := range runs {
		incomplete = incomplete || run.Status == collector.StatusPartial || run.Status == collector.StatusFailed
	}
	logf(stderr, "%d nodes, %d edges, %d warnings, written to %s", len(r.Nodes), len(r.Edges), warnings, where)
	if o.strict && incomplete {
		return exitIncomplete
	}
	return exitOK
}

// buildReport maps what the scan found to the output format. The report package
// does not know about hosts and collectors.
func buildReport(info host.Info, runs []collector.Run) report.Report {
	r := report.Report{
		BoxrayVersion: version(),
		Scan:          report.Scan{Transport: info.Transport, Elevated: info.Elevated},
		Host:          report.Host{Name: info.Name, OS: info.OS, Kernel: info.Kernel, Arch: info.Arch},
	}
	for _, run := range runs {
		r.Collectors = append(r.Collectors, report.Collector{
			Name: run.Name, Status: string(run.Status), DurationMS: run.Duration.Milliseconds(),
		})
		for _, d := range run.Diagnostics {
			r.Diagnostics = append(r.Diagnostics, report.Diagnostic{
				Level: string(d.Level), Code: d.Code, Collector: run.Name, Message: d.Message,
			})
		}
	}
	return r
}
