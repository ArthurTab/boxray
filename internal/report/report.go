// Package report defines and writes the JSON output, which is a public API.
// See .agents/docs/json-output.md before changing it.
package report

import (
	"cmp"
	"encoding/json"
	"io"
	"slices"
	"time"

	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/graph"
)

// SchemaVersion is the version of the output format, not of boxray.
const SchemaVersion = "1.6"

type Report struct {
	SchemaVersion string     `json:"schema_version"` // set by Write
	BoxrayVersion string     `json:"boxray_version"`
	Scan          Scan       `json:"scan"`
	Host          Host       `json:"host"`
	Nodes         []Node     `json:"nodes"`
	Edges         []Edge     `json:"edges"`
	Firewalls     []Firewall `json:"firewalls,omitempty"`
	// Problems is nil in results from before 1.6, which did not look for any.
	Problems    []Problem    `json:"problems"`
	Collectors  []Collector  `json:"collectors"`
	Diagnostics []Diagnostic `json:"diagnostics"`
	Pruned      int          `json:"pruned"`
}

type Scan struct {
	StartedAt  time.Time `json:"started_at"`
	DurationMS int64     `json:"duration_ms"`
	Transport  string    `json:"transport"`
	Elevated   bool      `json:"elevated"`
}

type Host struct {
	Name   string `json:"name"`
	OS     string `json:"os"`
	Kernel string `json:"kernel"`
	Arch   string `json:"arch"`
}

// The graph owns the types of its content.
type (
	Node         = graph.Node
	Listen       = graph.Listen
	Edge         = graph.Edge
	Firewall     = graph.Firewall
	FirewallRule = graph.FirewallRule
	Evidence     = graph.Evidence
	Diagnostic   = graph.Diagnostic
	Problem      = check.Problem
)

type Collector struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMS int64  `json:"duration_ms"`
}

// Write writes r as indented JSON, sorted, with empty lists as [].
func Write(w io.Writer, r Report) error {
	r.SchemaVersion = SchemaVersion
	r.Scan.StartedAt = r.Scan.StartedAt.UTC()
	r.Nodes = sorted(r.Nodes, func(a, b Node) int { return cmp.Compare(a.ID, b.ID) })
	r.Edges = sorted(r.Edges, func(a, b Edge) int { return cmp.Compare(a.ID, b.ID) })
	if len(r.Firewalls) > 0 {
		r.Firewalls = sorted(r.Firewalls, func(a, b Firewall) int {
			return cmp.Or(cmp.Compare(a.Tool, b.Tool), cmp.Compare(a.Family, b.Family))
		})
	}
	r.Problems = check.Sort(append([]Problem{}, r.Problems...))
	r.Collectors = sorted(r.Collectors, func(a, b Collector) int { return cmp.Compare(a.Name, b.Name) })
	r.Diagnostics = sorted(r.Diagnostics, func(a, b Diagnostic) int {
		return cmp.Or(
			cmp.Compare(a.Collector, b.Collector),
			cmp.Compare(a.Code, b.Code),
			cmp.Compare(a.Message, b.Message),
		)
	})
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

// sorted returns a sorted copy that is never nil, so that it encodes as [].
func sorted[T any](in []T, compare func(a, b T) int) []T {
	out := append([]T{}, in...)
	slices.SortStableFunc(out, compare)
	return out
}
