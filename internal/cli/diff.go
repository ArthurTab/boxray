package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/diff"
	"github.com/ArthurTab/boxray/internal/graph"
	"github.com/ArthurTab/boxray/internal/report"
	"github.com/ArthurTab/boxray/internal/store"
)

func runDiff(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		_, _ = fmt.Fprint(stdout, usage)
		return exitOK
	}
	if len(args) != 1 && len(args) != 2 || strings.HasPrefix(args[0], "-") {
		logf(stderr, "usage: boxray diff <machine>, or boxray diff <old.json> <new.json>")
		return exitUsage
	}
	var before, after []byte
	var err error
	if len(args) == 2 {
		if before, err = readScan(args[0]); err == nil {
			after, err = readScan(args[1])
		}
	} else {
		before, after, err = lastScans(args[0])
	}
	var a, b report.Report
	if err == nil {
		err = errors.Join(json.Unmarshal(before, &a), json.Unmarshal(after, &b))
	}
	if err != nil {
		logf(stderr, "%v", err)
		return exitNoResult
	}
	c := diff.Compare(a, b)
	when := func(r report.Report) string { return r.Scan.StartedAt.Local().Format(time.DateTime) }
	logf(stderr, "from %s to %s", when(a), when(b))
	for _, d := range c.Doubts {
		logf(stderr, "some differences may not be real: %s", doubt(d))
	}
	if c.Empty() {
		logf(stderr, "nothing changed")
	}
	writeChanges(stdout, c, a, b)
	return exitOK
}

// lastScans reads the last two scans of a saved machine.
func lastScans(name string) (before, after []byte, err error) {
	s, err := store.Open()
	if err != nil {
		return nil, nil, err
	}
	scans, err := s.Scans(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, fmt.Errorf("no machine is saved as %q", name)
	}
	if err != nil {
		return nil, nil, err
	}
	if len(scans) < 2 {
		return nil, nil, fmt.Errorf("%q has only one scan: scan it again with: boxray scan --save %s", name, name)
	}
	if after, err = s.ReadScan(name, scans[0]); err == nil {
		before, err = s.ReadScan(name, scans[1])
	}
	return before, after, err
}

func doubt(d diff.Doubt) string {
	switch d.Code {
	case "rights":
		return "only one of the scans had administrator rights"
	case "version":
		return "another version of boxray made each scan"
	case "all":
		return "only one of the scans kept everything, as with --all"
	case "host":
		return "the machines have different names"
	}
	return "these could not read everything in one of the scans: " + strings.Join(d.Collectors, ", ")
}

// writeChanges writes a line for each change, the most important first.
func writeChanges(w io.Writer, c diff.Changes, before, after report.Report) {
	// Names come from the machine: they must not control the terminal.
	line := func(format string, args ...any) {
		s := strings.Map(func(r rune) rune {
			if !unicode.IsPrint(r) {
				return '?'
			}
			return r
		}, fmt.Sprintf(format, args...))
		_, _ = fmt.Fprintln(w, s)
	}
	names := map[string]string{}
	for _, n := range slices.Concat(before.Nodes, after.Nodes) {
		names[n.ID] = n.Kind + " " + n.Name
	}
	problem := func(p check.Problem) string { return strings.TrimSpace(names[p.Node] + " " + p.Message) }
	for _, p := range c.Found {
		line("! %s", problem(p))
		line("    %s", p.Fix)
	}
	for _, n := range c.Added {
		line("+ %s", names[n.ID])
	}
	for _, n := range c.Removed {
		line("- %s", names[n.ID])
	}
	for _, change := range c.Changed {
		for _, f := range change.Fields {
			name, from, to := strings.TrimSpace(strings.ReplaceAll(f.Name, "_", " ")+" "+f.Port), f.From, f.To
			if f.Name == "leads_to" {
				from, to = targets(from, names), targets(to, names)
			}
			line("~ %s %s: %s: %s -> %s", change.Node.Kind, change.Node.Name, name, orNone(from), orNone(to))
		}
	}
	// The links of what is new or gone go without saying.
	both := func(e graph.Edge) bool {
		isEnd := func(n graph.Node) bool { return n.ID == e.From || n.ID == e.To }
		return !slices.ContainsFunc(c.Added, isEnd) && !slices.ContainsFunc(c.Removed, isEnd)
	}
	links := func(sign string, edges []graph.Edge) {
		for _, e := range edges {
			if both(e) {
				line("%s %s %s %s", sign, names[e.From], strings.ReplaceAll(e.Kind, "_", " "), names[e.To])
			}
		}
	}
	links("+", c.LinksAdded)
	links("-", c.LinksRemoved)
	for _, p := range c.Solved {
		line("= solved: %s", problem(p))
	}
}

func targets(ids string, names map[string]string) string {
	if ids == "" {
		return ""
	}
	var list []string
	for id := range strings.SplitSeq(ids, ",") {
		list = append(list, names[id])
	}
	return strings.Join(list, ", ")
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}
	return s
}
