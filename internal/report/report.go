// Package report defines and writes the JSON output, which is a public API.
// See .agents/docs/json-output.md before changing it.
package report

import (
	"cmp"
	"encoding/json"
	"io"
	"slices"
	"time"
)

// SchemaVersion is the version of the output format, not of boxray.
const SchemaVersion = "1.0"

type Report struct {
	SchemaVersion string       `json:"schema_version"` // set by Write
	BoxrayVersion string       `json:"boxray_version"`
	Scan          Scan         `json:"scan"`
	Host          Host         `json:"host"`
	Nodes         []Node       `json:"nodes"`
	Edges         []Edge       `json:"edges"`
	Collectors    []Collector  `json:"collectors"`
	Diagnostics   []Diagnostic `json:"diagnostics"`
	Pruned        int          `json:"pruned"`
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

type Node struct {
	ID         string            `json:"id"`
	Kind       string            `json:"kind"`
	Name       string            `json:"name"`
	Parent     string            `json:"parent,omitempty"`
	State      string            `json:"state,omitempty"`
	Listens    []Listen          `json:"listens,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type Listen struct {
	Address  string `json:"address"`
	Port     uint16 `json:"port"`
	Protocol string `json:"protocol"`
}

type Edge struct {
	ID         string     `json:"id"`
	From       string     `json:"from"`
	To         string     `json:"to"`
	Kind       string     `json:"kind"`
	Confidence string     `json:"confidence"`
	Domains    []string   `json:"domains,omitempty"`
	Evidence   []Evidence `json:"evidence"`
}

type Evidence struct {
	Collector string `json:"collector"`
	Detail    string `json:"detail"`
}

type Collector struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	DurationMS int64  `json:"duration_ms"`
}

type Diagnostic struct {
	Level     string `json:"level"`
	Code      string `json:"code"`
	Collector string `json:"collector,omitempty"` // empty when correlation reports it
	Message   string `json:"message"`
}

// Write writes r as indented JSON, sorted, with empty lists as [].
func Write(w io.Writer, r Report) error {
	r.SchemaVersion = SchemaVersion
	r.Scan.StartedAt = r.Scan.StartedAt.UTC()
	r.Nodes = sorted(r.Nodes, func(a, b Node) int { return cmp.Compare(a.ID, b.ID) })
	r.Edges = sorted(r.Edges, func(a, b Edge) int { return cmp.Compare(a.ID, b.ID) })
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
