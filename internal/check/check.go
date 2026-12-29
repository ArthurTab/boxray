// Package check lets collectors describe what can be wrong with what they find, and
// looks for it once everything is linked. See .agents/docs/collectors.md.
package check

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/graph"
)

// What checks look at. Collectors never import graph.
type (
	Node         = graph.Node
	Listen       = graph.Listen
	Edge         = graph.Edge
	Evidence     = graph.Evidence
	Firewall     = graph.Firewall
	FirewallRule = graph.FirewallRule
)

type Level string

const (
	// Critical is broken, or open to anyone who tries.
	Critical Level = "critical"
	// Warning will break, or is probably not what was meant.
	Warning Level = "warning"
	// Info is worth a look, and can be on purpose.
	Info Level = "info"
)

// Check is one thing that can be wrong. It has either Node or Machine.
type Check struct {
	Code  string // stable and machine-readable, e.g. "database_open"
	Level Level
	// Message goes after the name of the node: "is open to everyone." For Machine, it
	// is a whole sentence. It is always the same: the node has the details.
	Message string
	Fix     string // what the reader can do: boxray never changes anything

	// Node tells whether something is wrong with this node.
	Node func(m *Machine, n Node) bool
	// Machine tells whether something is wrong with the machine as a whole.
	Machine func(m *Machine) bool
	// Absence means that it is about something that was not found. It only runs with
	// administrator rights, and if the collector could read everything.
	Absence bool
	// Needs names the other collectors that would have found it. With Absence, they
	// must have read everything too.
	Needs []string
}

// Problem is a check that found something. The JSON tags are those of the output
// format, a public API: see .agents/docs/json-output.md.
type Problem struct {
	Code      string `json:"code"`
	Level     Level  `json:"level"`
	Collector string `json:"collector"`
	Node      string `json:"node,omitempty"` // empty when it is about the whole machine
	Message   string `json:"message"`
	Fix       string `json:"fix"`
}

// Machine is all that is known, before anything is left out.
type Machine struct {
	At        time.Time // of the scan
	Elevated  bool
	Nodes     []Node
	Firewalls []Firewall
	// Complete has the names of the collectors that could read everything.
	Complete map[string]bool

	out, in map[string][]Edge
}

// NewMachine prepares a graph for checks.
func NewMachine(g graph.Graph, at time.Time, elevated bool, complete map[string]bool) *Machine {
	m := &Machine{At: at, Elevated: elevated, Complete: complete, Nodes: g.Nodes, Firewalls: g.Firewalls, out: map[string][]Edge{}, in: map[string][]Edge{}}
	for _, e := range g.Edges {
		m.out[e.From] = append(m.out[e.From], e)
		m.in[e.To] = append(m.in[e.To], e)
	}
	return m
}

// From returns the links that start from a node.
func (m *Machine) From(n Node) []Edge { return m.out[n.ID] }

// To returns the links that lead to a node.
func (m *Machine) To(n Node) []Edge { return m.in[n.ID] }

// Any tells whether a node is like that.
func (m *Machine) Any(like func(Node) bool) bool { return slices.ContainsFunc(m.Nodes, like) }

// Run looks for what one collector described. ok is false if a check crashed: what the others found is kept.
func Run(m *Machine, collector string, checks []Check) (found []Problem, ok bool) {
	ok = true
	for _, c := range checks {
		looked := m.Elevated && m.Complete[collector] && !slices.ContainsFunc(c.Needs, func(name string) bool { return !m.Complete[name] })
		if c.Absence && !looked {
			continue
		}
		problems, done := c.run(m, collector)
		found, ok = append(found, problems...), ok && done
	}
	return found, ok
}

func (c Check) run(m *Machine, collector string) (found []Problem, ok bool) {
	// The panic value is dropped, as for collectors.
	defer func() { ok = recover() == nil }()
	add := func(node string) {
		found = append(found, Problem{Code: c.Code, Level: c.Level, Collector: collector, Node: node, Message: c.Message, Fix: c.Fix})
	}
	if c.Machine != nil && c.Machine(m) {
		add("")
	}
	if c.Node != nil {
		for _, n := range m.Nodes {
			if c.Node(m, n) {
				add(n.ID)
			}
		}
	}
	return found, true
}

// Sort puts the worst first, and drops what several collectors found.
func Sort(found []Problem) []Problem {
	levels := []Level{Critical, Warning, Info}
	slices.SortFunc(found, func(a, b Problem) int {
		return cmp.Or(
			cmp.Compare(slices.Index(levels, a.Level), slices.Index(levels, b.Level)),
			cmp.Compare(a.Code, b.Code), cmp.Compare(a.Node, b.Node), cmp.Compare(a.Collector, b.Collector),
		)
	})
	return slices.CompactFunc(found, func(a, b Problem) bool { return a.Code == b.Code && a.Node == b.Node })
}

// Runs tells whether one of these programs runs in a node. Linux cuts their names
// after 15 bytes.
func Runs(n Node, programs ...string) bool {
	return slices.ContainsFunc(programs, func(p string) bool { return slices.Contains(n.Programs, p) })
}

// IsImage tells whether a node is a container of one of these images, whatever its
// registry and tag: "portainer/portainer-ce".
func IsImage(n Node, images ...string) bool {
	image, _, _ := strings.Cut(n.Attributes["image"], "@")
	if i := strings.LastIndexByte(image, ':'); i > strings.LastIndexByte(image, '/') {
		image = image[:i]
	}
	return image != "" && slices.ContainsFunc(images, func(want string) bool {
		return image == want || strings.HasSuffix(image, "/"+want)
	})
}

// IsOpen tells whether everyone can reach a port, as far as boxray knows. It is false
// when a firewall is active, but not understood: that is already in the diagnostics.
// A router or a hosting provider can still stop them.
func IsOpen(l Listen) bool {
	return !l.Unsure && (l.Reach == "any" || l.Reach == "public") && l.Firewall != "blocked" && l.Firewall != "limited" && len(l.LimitedTo) == 0
}

// HasOpen tells whether a node has one of these TCP ports open to everyone, or any
// port without a list. For a container, they are those inside: 5432 for "80:5432".
func HasOpen(n Node, ports ...uint16) bool {
	return slices.ContainsFunc(n.Listens, func(l Listen) bool {
		return IsOpen(l) && (len(ports) == 0 || l.Protocol == "tcp" && slices.Contains(ports, cmp.Or(l.Inside, l.Port)))
	})
}
