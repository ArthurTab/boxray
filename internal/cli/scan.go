package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"slices"
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collectors"
	"github.com/ArthurTab/boxray/internal/graph"
	"github.com/ArthurTab/boxray/internal/host"
	"github.com/ArthurTab/boxray/internal/report"
	"github.com/ArthurTab/boxray/internal/store"
)

// collectorTimeout stops one stuck command from holding the whole scan.
const collectorTimeout = 60 * time.Second

type options struct {
	output      string // "" and "-" mean stdout
	save        string // name of a saved machine, instead of output
	host        string // "" means this machine
	sudo        bool
	sudoGiven   bool // even as --sudo=false, which wins over the saved setting
	askPassword bool
	sample      time.Duration
	timeout     time.Duration
	strict      bool
	verbose     bool
	only        []string // service collectors; empty means all
	skip        []string // collectors, wins over only
	all         bool

	store   *store.Store // with save
	machine store.Machine
}

func parseScan(args []string, stderr io.Writer) (options, error) {
	var o options
	flags := flag.NewFlagSet("boxray scan", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.StringVar(&o.output, "output", "", "write the JSON to this `path`; stdout without it, or with -")
	flags.StringVar(&o.output, "o", "", "short for --output `path`")
	flags.Func("save", "keep the result under the `name` of a machine, for boxray ui; its address is remembered", func(s string) error {
		if !store.ValidName(s) {
			return errors.New("not a name: use lowercase letters, digits, \".\", \"-\" and \"_\"")
		}
		o.save = s
		return nil
	})
	flags.Func("host", "scan this `destination` over SSH instead of this machine", func(s string) error {
		// An empty value, say from an unset variable, must not silently scan
		// this machine. A leading "-" would be read as an option by ssh.
		if s == "" || strings.HasPrefix(s, "-") {
			return errors.New("not a destination")
		}
		o.host = s
		return nil
	})
	flags.BoolVar(&o.sudo, "sudo", false, "run privileged commands through sudo -n")
	flags.BoolVar(&o.askPassword, "ask-sudo-password", false, "as --sudo, prompting for the password")
	service := func(c collector.Collector) bool { return c.Info().Phase == collector.Service }
	every := func(collector.Collector) bool { return true }
	flags.Func("only", "comma-separated `names` of the service collectors to run; base collectors always run", names(&o.only, service))
	flags.Func("skip", "comma-separated `names` of collectors not to run", names(&o.skip, every))
	flags.BoolVar(&o.all, "all", false, "keep the nodes that are normally pruned")
	flags.DurationVar(&o.sample, "sample", 0, "watch connections for this long, e.g. 30s; 0 means one look")
	flags.DurationVar(&o.timeout, "timeout", 0, "limit for the whole scan without --sample, e.g. 2m; 0 means none")
	flags.BoolVar(&o.strict, "strict", false, "exit with code 3 if any collector was partial or failed")

	const verbose = "log each command run on the target to stderr"
	flags.BoolVar(&o.verbose, "verbose", false, verbose)
	flags.BoolVar(&o.verbose, "v", false, "short for --verbose")

	err := flags.Parse(args) // reports its own errors to stderr
	if err != nil {
		return o, err
	}
	if flags.NArg() > 0 {
		err = fmt.Errorf("unexpected argument %q", flags.Arg(0))
	} else if o.timeout < 0 || o.sample < 0 {
		err = errors.New("--timeout and --sample cannot be negative")
	} else if o.save != "" && o.output != "" {
		err = errors.New("--save chooses where the result goes: leave out --output")
	}
	flags.Visit(func(f *flag.Flag) { o.sudoGiven = o.sudoGiven || f.Name == "sudo" })
	if err != nil {
		logf(stderr, "%v", err)
	}
	return o, err
}

// names parses a list of collector names, of the kind that valid accepts.
func names(into *[]string, valid func(collector.Collector) bool) func(string) error {
	return func(s string) error {
		var known []string
		for _, c := range collectors.All() {
			if valid(c) {
				known = append(known, c.Info().Name)
			}
		}
		for name := range strings.SplitSeq(s, ",") {
			if !slices.Contains(known, name) {
				return fmt.Errorf("unknown collector %q, expected one of: %s", name, strings.Join(known, ", "))
			}
			*into = append(*into, name)
		}
		return nil
	}
}

func runScan(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	o, err := parseScan(args, stderr)
	if errors.Is(err, flag.ErrHelp) {
		return exitOK
	}
	if err != nil {
		return exitUsage
	}
	if o.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, o.timeout+o.sample)
		defer cancel()
	}
	if o.save != "" {
		if err := o.useMachine(); err != nil {
			logf(stderr, "%v", err)
			return exitNoResult
		}
		where := o.host
		if where == "" {
			where = "this machine"
		}
		logf(stderr, "scanning %s as %q", where, o.save)
	}
	h, closeHost, err := openHost(ctx, o, stderr)
	if err != nil {
		hint := ""
		if errors.Is(err, host.ErrNotLinux) && o.host == "" {
			hint = "; use --host <destination> to scan a Linux machine over SSH"
		} else if errors.Is(err, host.ErrSudoPassword) {
			hint = "; use --ask-sudo-password to type it"
		}
		logf(stderr, "%v%s", err, hint)
		return exitNoResult
	}
	defer closeHost()
	return scan(ctx, o, h, collectors.All(), stdout, stderr)
}

// useMachine completes the options with what is saved about the machine, and
// decides what to save. It never mixes the scans of two machines under one name.
func (o *options) useMachine() error {
	var err error
	if o.store, err = store.Open(); err != nil {
		return err
	}
	m, err := o.store.Machine(o.save)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		m = store.Machine{Name: o.save, Host: o.host, Local: o.host == ""}
	case err != nil:
		return err
	case m.Host == "" && !m.Local: // only imported results so far
		if o.host == "" {
			return fmt.Errorf("the address of %q is not known: add --host <destination>", m.Name)
		}
		m.Host = o.host
	case o.host != "" && o.host != m.Host:
		return fmt.Errorf("%q is another machine, %s: choose another name, or remove it with: boxray machines remove %s", m.Name, m.Address(), m.Name)
	}
	if !o.sudoGiven && !o.askPassword {
		o.sudo = m.Sudo
	}
	m.Sudo = o.sudo || o.askPassword
	o.host, o.machine = m.Host, m
	return nil
}

func openHost(ctx context.Context, o options, stderr io.Writer) (host.Host, func(), error) {
	opts := host.Options{Sudo: o.sudo || o.askPassword, Stderr: stderr}
	if o.askPassword {
		opts.AskPassword = askPassword
	}
	if o.verbose {
		logger := log.New(stderr, "boxray: ", 0) // safe for concurrent use
		// %q: an argument may come from the target, control characters included.
		opts.Log = func(argv []string) { logger.Printf("run %q", argv) }
	}
	if o.host == "" {
		h, err := host.NewLocal(ctx, opts)
		return h, func() {}, err
	}
	h, err := host.NewSSH(ctx, o.host, opts)
	if err != nil {
		return nil, nil, err
	}
	return h, h.Close, nil
}

func scan(ctx context.Context, o options, h host.Host, cs []collector.Collector, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	w, commit, where := stdout, func() error { return nil }, "stdout"
	start := time.Now()
	switch {
	case o.save != "":
		f, err := o.store.Create(o.machine, start)
		if err != nil {
			return fail(fmt.Errorf("save the result: %w", err))
		}
		defer f.Discard()
		w, commit, where = f, f.Commit, f.Path()
	case o.output != "" && o.output != "-":
		f, err := store.Create(o.output)
		if err != nil {
			return fail(fmt.Errorf("open output: %w", err))
		}
		defer f.Discard()
		w, commit, where = f, f.Commit, o.output
	}

	var selected []collector.Collector
	var skipped []report.Collector
	for _, c := range cs {
		info := c.Info()
		left := len(o.only) > 0 && info.Phase == collector.Service && !slices.Contains(o.only, info.Name)
		if left || slices.Contains(o.skip, info.Name) {
			skipped = append(skipped, report.Collector{Name: info.Name, Status: "skipped"})
		} else {
			selected = append(selected, c)
		}
	}
	runs, err := collector.RunAll(ctx, collector.Input{Host: h, Sample: o.sample}, selected, collectorTimeout+o.sample)
	if err != nil {
		return fail(err)
	}
	r := buildReport(h.Info(), runs, selected, start.Truncate(time.Second), o.all)
	r.Collectors = append(r.Collectors, skipped...)
	r.Scan.DurationMS = time.Since(start).Milliseconds()
	if err := report.Write(w, r); err != nil {
		return fail(fmt.Errorf("write output: %w", err))
	}
	if err := commit(); err != nil {
		return fail(fmt.Errorf("write output: %w", err))
	}

	problems, warnings, incomplete, denied := 0, 0, false, false
	for _, p := range r.Problems {
		if p.Level != check.Info {
			problems++
		}
	}
	for _, d := range r.Diagnostics {
		if d.Level == string(collector.LevelWarning) {
			warnings++
		}
		denied = denied || d.Code == "permission_denied"
	}
	for _, run := range runs {
		incomplete = incomplete || run.Status == collector.StatusPartial || run.Status == collector.StatusFailed
	}
	logf(stderr, "%d nodes, %d edges, %d problems, %d warnings, written to %s", len(r.Nodes), len(r.Edges), problems, warnings, where)
	if denied && !h.Info().Elevated {
		logf(stderr, "permissions hid some information; --sudo gives a fuller result")
	}
	if o.strict && incomplete {
		return exitIncomplete
	}
	return exitOK
}

// buildReport maps what the scan found to the output format. The report package
// does not know about hosts and collectors.
// cs are the collectors that ran, in the same order.
func buildReport(info host.Info, runs []collector.Run, cs []collector.Collector, start time.Time, keepAll bool) report.Report {
	r := report.Report{
		BoxrayVersion: version(),
		Scan:          report.Scan{StartedAt: start, Transport: info.Transport, Elevated: info.Elevated},
		Host:          report.Host{Name: info.Name, OS: info.OS, Kernel: info.Kernel, Arch: info.Arch},
	}
	var sources []graph.Source
	complete := map[string]bool{}
	for _, run := range runs {
		sources = append(sources, graph.Source{Collector: run.Name, Facts: run.Facts})
		complete[run.Name] = run.Status == collector.StatusOK || run.Status == collector.StatusAbsent
		r.Collectors = append(r.Collectors, report.Collector{
			Name: run.Name, Status: string(run.Status), DurationMS: run.Duration.Milliseconds(),
		})
		for _, d := range run.Diagnostics {
			r.Diagnostics = append(r.Diagnostics, report.Diagnostic{
				Level: string(d.Level), Code: d.Code, Collector: run.Name, Message: d.Message,
			})
		}
	}
	g := graph.Build(sources, info.Name, true)
	m := check.NewMachine(g, start, info.Elevated, complete)
	var wrong []string // nodes that must stay
	for i, c := range cs {
		c, ok := c.(collector.Checker)
		if !ok || runs[i].Status == collector.StatusFailed {
			continue
		}
		found, ok := check.Run(m, runs[i].Name, c.Checks())
		r.Problems = append(r.Problems, found...)
		for _, p := range found {
			wrong = append(wrong, p.Node)
		}
		if !ok {
			r.Diagnostics = append(r.Diagnostics, report.Diagnostic{
				Level: string(collector.LevelWarning), Code: "check_failed", Collector: runs[i].Name,
				Message: "one of its checks crashed, so a problem may be missing",
			})
		}
	}
	if !keepAll {
		g = g.Prune(wrong)
	}
	r.Nodes, r.Edges, r.Firewalls, r.Pruned = g.Nodes, g.Edges, g.Firewalls, g.Pruned
	r.Diagnostics = append(r.Diagnostics, g.Diagnostics...)
	return r
}
