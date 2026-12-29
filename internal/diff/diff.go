// Package diff tells what changed on a machine between two scans. It leaves out what
// changes by itself, such as connections that are open at one moment: see
// .agents/docs/cli.md.
package diff

import (
	"cmp"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/graph"
	"github.com/ArthurTab/boxray/internal/report"
)

// Changes is what differs. The JSON is for the page of boxray ui, and not a public
// format.
type Changes struct {
	Added   []graph.Node `json:"added"`
	Removed []graph.Node `json:"removed"`
	Changed []Change     `json:"changed"`
	// Links include those of the nodes above.
	LinksAdded   []graph.Edge `json:"links_added"`
	LinksRemoved []graph.Edge `json:"links_removed"`
	// Nil when one of the scans did not look for problems.
	Found  []check.Problem `json:"found"`
	Solved []check.Problem `json:"solved"`
	Doubts []Doubt         `json:"doubts"`
}

// Change is what differs in something that is in both scans.
type Change struct {
	Node   graph.Node `json:"node"` // as it is now; without ID for a firewall
	Fields []Field    `json:"fields"`
}

// Field is one value, "" when there is none.
type Field struct {
	// Name is "state", "port", "leads_to", "incoming" or the name of an attribute.
	Name string `json:"name"`
	Port string `json:"port,omitempty"` // "5432/tcp", for "port"
	// From and To are one of the accesses below for a port, and IDs for "leads_to".
	From string `json:"from"`
	To   string `json:"to"`
}

// Who can reach a port, from the fewest to the most. The page has the same in
// frontend/src/helpers/ports.ts.
const (
	Local   = "local"
	Limited = "limited"
	Open    = "open"
)

// Doubt is a reason why a difference may come from the scans and not the machine.
type Doubt struct {
	Code       string   `json:"code"` // "rights", "version", "host", "all" or "collectors"
	Collectors []string `json:"collectors,omitempty"`
}

// Empty tells whether nothing changed.
func (c Changes) Empty() bool {
	return len(c.Added)+len(c.Removed)+len(c.Changed)+len(c.LinksAdded)+len(c.LinksRemoved)+len(c.Found)+len(c.Solved) == 0
}

// Compare tells what changed from before to after.
func Compare(before, after report.Report) Changes {
	a, b := newScan(before), newScan(after)
	c := Changes{Doubts: doubts(before, after), Changed: firewalls(before, after)}
	c.Added, c.Removed = missing(b, a), missing(a, b)
	c.LinksAdded, c.LinksRemoved = missingLinks(b, a), missingLinks(a, b)
	for _, now := range after.Nodes {
		if old, ok := a.nodes[now.ID]; ok {
			if fields := compare(a, b, old, now); len(fields) > 0 {
				c.Changed = append(c.Changed, Change{now, fields})
			}
		}
	}
	if before.Problems != nil && after.Problems != nil {
		c.Found, c.Solved = missingProblems(after, before), missingProblems(before, after)
	}
	return c
}

// scan is a report with what is needed to find things in it.
type scan struct {
	report.Report
	nodes     map[string]graph.Node
	links     map[string]bool
	lasting   map[string]bool            // nodes with a link that is not a mere connection
	fleeting  map[string]bool            // nodes with only connections
	troubled  map[string]bool            // nodes with a problem
	triggered map[string]bool            // units that something else starts
	leads     map[string]map[string]bool // targets by name of domain
}

func newScan(r report.Report) scan {
	s := scan{r, map[string]graph.Node{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]map[string]bool{}}
	for _, n := range r.Nodes {
		s.nodes[n.ID] = n
	}
	for _, p := range r.Problems {
		s.troubled[p.Node] = true
	}
	for _, e := range r.Edges {
		s.links[e.ID] = true
		switch {
		case e.Kind == "triggers":
			s.triggered[e.To] = true
		case minor(e):
			s.fleeting[e.From], s.fleeting[e.To] = true, true
		default:
			s.lasting[e.From], s.lasting[e.To] = true, true
		}
		if e.Kind == "routes_to" {
			for _, d := range e.Domains {
				if s.leads[d] == nil {
					s.leads[d] = map[string]bool{}
				}
				s.leads[d][e.To] = true
			}
		}
	}
	// A timer is only there with what it starts.
	for _, e := range r.Edges {
		if e.Kind == "triggers" && s.comesAndGoes(s.nodes[e.To]) {
			s.fleeting[e.From] = true
		}
	}
	return s
}

// minor tells whether a link says little: a connection comes and goes, and a timer is
// listed itself. A connection that is declared somewhere has another kind.
func minor(e graph.Edge) bool { return e.Kind == "connects_to" || e.Kind == "triggers" }

// session matches units that exist while someone is there, or a command runs.
var session = regexp.MustCompile(`^(session-.*\.scope|user@.*\.service|run-.*)$`)

// comesAndGoes tells whether a node is only there because of what it did during the
// scan, or of a problem, which is listed itself. boxray keeps the others without any
// link on purpose, so they count.
func (s scan) comesAndGoes(n graph.Node) bool {
	if n.Kind == "unit" && session.MatchString(n.Name) {
		return true
	}
	if s.lasting[n.ID] || len(ports(n)) > 0 || len(n.Attributes) > 0 {
		return false
	}
	switch n.Kind {
	case "unit":
		return s.troubled[n.ID] || s.fleeting[n.ID] && health(n) != "failed"
	case "process":
		return s.fleeting[n.ID] || len(n.Listens) > 0 // temporary ports
	}
	return n.Kind == "external" && s.fleeting[n.ID]
}

// missing returns the nodes of s that are not in other.
func missing(s, other scan) []graph.Node {
	list := []graph.Node{}
	for _, n := range s.Nodes {
		if _, ok := other.nodes[n.ID]; !ok && !s.comesAndGoes(n) {
			list = append(list, n)
		}
	}
	return list
}

func missingLinks(s, other scan) []graph.Edge {
	list := []graph.Edge{}
	for _, e := range s.Edges {
		if !other.links[e.ID] && !minor(e) {
			list = append(list, e)
		}
	}
	return list
}

func missingProblems(r, other report.Report) []check.Problem {
	list := []check.Problem{}
	for _, p := range r.Problems {
		if !slices.ContainsFunc(other.Problems, func(o check.Problem) bool { return o.Code == p.Code && o.Node == p.Node }) {
			list = append(list, p)
		}
	}
	return list
}

// ignored are the attributes that change by themselves. Checks tell when one of them
// matters.
var ignored = []string{"health", "restarts", "certificate_issued", "certificate_expires", "certificate_by", "custom"}

func compare(a, b scan, old, now graph.Node) (fields []Field) {
	add := func(name, port, from, to string) {
		if from != to {
			fields = append(fields, Field{name, port, from, to})
		}
	}
	from, to := health(old), health(now)
	// What a timer or a socket starts often runs and stops.
	often := a.triggered[now.ID] || b.triggered[now.ID]
	if from != to && (!often || from == "failed" || to == "failed") {
		add("state", "", old.State, now.State)
	}

	before, after := ports(old), ports(now)
	for _, port := range slices.SortedFunc(maps.Keys(union(before, after)), byNumber) {
		add("port", port, before[port], after[port])
	}
	for _, name := range slices.Sorted(maps.Keys(union(old.Attributes, now.Attributes))) {
		if !slices.Contains(ignored, name) {
			add(name, "", old.Attributes[name], now.Attributes[name])
		}
	}
	if now.Kind == "domain" {
		add("leads_to", "", join(a.leads[old.Name]), join(b.leads[now.Name]))
	}
	return fields
}

func join(set map[string]bool) string { return strings.Join(slices.Sorted(maps.Keys(set)), ",") }

func union(a, b map[string]string) map[string]string {
	all := maps.Clone(a)
	if all == nil {
		all = map[string]string{}
	}
	maps.Copy(all, b)
	return all
}

// health sums up the state of a node. That of a unit has many words for the same.
func health(n graph.Node) string {
	switch {
	case n.State == "failed" || n.State == "auto-restart":
		return "failed"
	case n.Kind != "unit" || n.State == "dead" || n.State == "":
		return n.State
	}
	return "active"
}

// temporary is the first port that Linux gives to programs that ask for any.
const temporary = 32768

// ports tells who can reach each port of a node, as "443/tcp". The addresses that
// one listens on are summed up.
func ports(n graph.Node) map[string]string {
	all := map[string]string{}
	accesses := []string{"", Local, Limited, Open}
	for _, l := range n.Listens {
		access := Open
		switch {
		case l.Reach == "loopback" || l.Firewall == "blocked" || strings.HasPrefix(l.Address, "127.") || l.Address == "::1":
			access = Local
		case l.Reach == "vpn" || l.Firewall == "limited" || len(l.LimitedTo) > 0:
			access = Limited
		}
		if l.Port >= temporary && (l.Protocol == "udp" || access == Local) {
			continue
		}
		port := strconv.Itoa(int(l.Port)) + "/" + l.Protocol
		if slices.Index(accesses, access) > slices.Index(accesses, all[port]) {
			all[port] = access
		}
	}
	return all
}

func byNumber(a, b string) int {
	number := func(s string) int {
		s, _, _ = strings.Cut(s, "/")
		n, _ := strconv.Atoi(s)
		return n
	}
	return cmp.Or(cmp.Compare(number(a), number(b)), cmp.Compare(a, b))
}

// firewalls only compares whether each works, and what it does by default. What its
// rules change shows on the ports.
func firewalls(before, after report.Report) []Change {
	list := []Change{}
	sum := func(r report.Report) map[string]string {
		all := map[string]string{}
		for _, f := range r.Firewalls {
			value := "inactive"
			if f.Active {
				value = cmp.Or(f.Incoming, "active")
			}
			all[f.Tool+" "+f.Family] = value
		}
		return all
	}
	old, now := sum(before), sum(after)
	for _, name := range slices.Sorted(maps.Keys(union(old, now))) {
		if old[name] != now[name] {
			list = append(list, Change{graph.Node{Kind: "firewall", Name: name}, []Field{{Name: "incoming", From: old[name], To: now[name]}}})
		}
	}
	return list
}

func doubts(before, after report.Report) []Doubt {
	list := []Doubt{}
	if before.Host.Name != after.Host.Name {
		list = append(list, Doubt{Code: "host"})
	}
	if before.Scan.Elevated != after.Scan.Elevated {
		list = append(list, Doubt{Code: "rights"})
	}
	if before.BoxrayVersion != after.BoxrayVersion {
		list = append(list, Doubt{Code: "version"})
	}
	if (before.Pruned == 0) != (after.Pruned == 0) {
		list = append(list, Doubt{Code: "all"})
	}
	// "absent" is an answer too: nothing is there.
	complete := func(r report.Report) map[string]bool {
		all := map[string]bool{}
		for _, c := range r.Collectors {
			all[c.Name] = c.Status == "ok" || c.Status == "absent"
		}
		return all
	}
	old, now := complete(before), complete(after)
	var names []string
	for name, ok := range now {
		if was, known := old[name]; known && was != ok {
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		slices.Sort(names)
		list = append(list, Doubt{Code: "collectors", Collectors: names})
	}
	return list
}
