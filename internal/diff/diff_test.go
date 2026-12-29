package diff

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/graph"
	"github.com/ArthurTab/boxray/internal/report"
)

func read(t *testing.T, name string) (r report.Report) {
	t.Helper()
	data, err := os.ReadFile("../../examples/" + name + ".json")
	if err == nil {
		err = json.Unmarshal(data, &r)
	}
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSameScan(t *testing.T) {
	for _, name := range []string{"homelab", "vps"} {
		if c := Compare(read(t, name), read(t, name)); !c.Empty() || len(c.Doubts) > 0 {
			t.Errorf("%s: %+v", name, c)
		}
	}
}

func edge(from, kind, to string, domains ...string) graph.Edge {
	return graph.Edge{ID: from + "|" + kind + "|" + to, From: from, To: to, Kind: kind, Domains: domains}
}

func on(address string, port uint16, protocol, reach, firewall string) graph.Listen {
	return graph.Listen{Address: address, Port: port, Protocol: protocol, Reach: reach, Firewall: firewall}
}

func TestWhatMatters(t *testing.T) {
	before := report.Report{
		Problems: []check.Problem{{Code: "old", Node: "x"}, {Code: "same"}},
		Nodes: []graph.Node{
			{ID: "container:docker/db", Kind: "container", State: "running", Attributes: map[string]string{"image": "postgres:16"}, Listens: []graph.Listen{on("127.0.0.1", 5432, "tcp", "loopback", "")}},
			{ID: "container:docker/a"}, {ID: "container:docker/b"},
			{ID: "domain:x.org", Kind: "domain", Name: "x.org"},
			{ID: "domain:gone.org", Kind: "domain", Name: "gone.org"},
			{ID: "unit:api.service", Kind: "unit", State: "running"},
		},
		Edges:     []graph.Edge{edge("unit:caddy", "routes_to", "container:docker/a", "x.org", "gone.org")},
		Firewalls: []graph.Firewall{{Tool: "ufw", Family: "ipv4", Active: true, Incoming: "deny"}},
	}
	after := report.Report{
		Problems: []check.Problem{{Code: "new"}, {Code: "same"}},
		Nodes: []graph.Node{
			{ID: "container:docker/db", Kind: "container", State: "running", Attributes: map[string]string{"image": "postgres:17"}, Listens: []graph.Listen{on("0.0.0.0", 5432, "tcp", "any", "")}},
			{ID: "container:docker/a"}, {ID: "container:docker/b"}, {ID: "container:docker/new", Kind: "container"},
			{ID: "domain:x.org", Kind: "domain", Name: "x.org"},
			{ID: "unit:api.service", Kind: "unit", State: "failed"},
		},
		Edges:     []graph.Edge{edge("unit:caddy", "routes_to", "container:docker/b", "x.org")},
		Firewalls: []graph.Firewall{{Tool: "ufw", Family: "ipv4"}},
	}
	c := Compare(before, after)
	if len(c.Added) != 1 || c.Added[0].ID != "container:docker/new" || len(c.Removed) != 1 || c.Removed[0].ID != "domain:gone.org" {
		t.Errorf("nodes: +%+v -%+v", c.Added, c.Removed)
	}
	if len(c.Found) != 1 || c.Found[0].Code != "new" || len(c.Solved) != 1 || c.Solved[0].Code != "old" {
		t.Errorf("problems: +%+v -%+v", c.Found, c.Solved)
	}
	if len(c.LinksAdded) != 1 || len(c.LinksRemoved) != 1 {
		t.Errorf("links: +%+v -%+v", c.LinksAdded, c.LinksRemoved)
	}
	var fields []Field
	for _, change := range c.Changed {
		fields = append(fields, change.Fields...)
	}
	if want := []Field{
		{"incoming", "", "deny", "inactive"},
		{"port", "5432/tcp", Local, Open},
		{"image", "", "postgres:16", "postgres:17"},
		{"leads_to", "", "container:docker/a", "container:docker/b"},
		{"state", "", "running", "failed"},
	}; !slices.Equal(fields, want) {
		t.Errorf("fields:\n got %v\nwant %v", fields, want)
	}
}

// Each of these changes between two scans of a machine that nobody touched.
func TestNoise(t *testing.T) {
	timer := edge("unit:job.timer", "triggers", "unit:job.service")
	before := report.Report{
		Nodes: []graph.Node{
			{ID: "container:docker/a", Kind: "container", State: "running", Attributes: map[string]string{"health": "starting"}},
			{ID: "unit:job.service", Kind: "unit", State: "dead"}, {ID: "unit:job.timer", Kind: "unit", State: "waiting"},
			{ID: "unit:apt.service", Kind: "unit", State: "running"}, {ID: "unit:apt.timer", Kind: "unit", State: "waiting"}, {ID: "external:192.0.2.1:443", Kind: "external"},
			{ID: "domain:x.org", Kind: "domain", Attributes: map[string]string{"certificate_expires": "2026-01-01T00:00:00Z"}},
		},
		Edges: []graph.Edge{timer, edge("unit:apt.timer", "triggers", "unit:apt.service"), edge("unit:apt.service", "connects_to", "external:192.0.2.1:443")},
	}
	after := report.Report{
		Nodes: []graph.Node{
			{ID: "container:docker/a", Kind: "container", State: "running", Attributes: map[string]string{"health": "healthy", "restarts": "1"}, Listens: []graph.Listen{on("127.0.0.1", 40123, "tcp", "loopback", ""), on("*", 50123, "udp", "any", "")}},
			{ID: "unit:job.service", Kind: "unit", State: "running"}, {ID: "unit:job.timer", Kind: "unit", State: "running"},
			{ID: "unit:session-4.scope", Kind: "unit", Name: "session-4.scope", Listens: []graph.Listen{on("*", 22, "tcp", "any", "")}},
			{ID: "domain:x.org", Kind: "domain", Attributes: map[string]string{"certificate_expires": "2026-04-01T00:00:00Z"}},
		},
		Edges: []graph.Edge{timer},
	}
	if c := Compare(before, after); !c.Empty() {
		t.Errorf("%+v", c)
	}
}

func TestNewTimer(t *testing.T) {
	after := report.Report{
		Nodes: []graph.Node{{ID: "unit:a.service", Kind: "unit", State: "dead"}, {ID: "unit:a.timer", Kind: "unit", State: "waiting"}},
		Edges: []graph.Edge{edge("unit:a.timer", "triggers", "unit:a.service")},
	}
	if c := Compare(report.Report{}, after); len(c.Added) != 2 {
		t.Errorf("%+v", c.Added)
	}
}

func TestDoubts(t *testing.T) {
	before := report.Report{BoxrayVersion: "1", Collectors: []report.Collector{{Name: "a", Status: "ok"}, {Name: "b", Status: "ok"}, {Name: "c", Status: "absent"}}}
	after := report.Report{BoxrayVersion: "2", Pruned: 9, Scan: report.Scan{Elevated: true}, Collectors: []report.Collector{{Name: "a", Status: "failed"}, {Name: "b", Status: "absent"}, {Name: "c", Status: "ok"}}}
	c := Compare(before, after)
	if len(c.Doubts) != 4 || c.Doubts[0].Code != "rights" || c.Doubts[1].Code != "version" || c.Doubts[2].Code != "all" || !slices.Equal(c.Doubts[3].Collectors, []string{"a"}) {
		t.Errorf("%+v", c.Doubts)
	}
	if c.Found != nil {
		t.Error("old results have no problems to compare")
	}
}

func TestUnitsWithoutPort(t *testing.T) {
	after := report.Report{
		Nodes: []graph.Node{
			{ID: "unit:bot.service", Kind: "unit", State: "running", Attributes: map[string]string{"custom": "yes"}}, // only connects
			{ID: "unit:logrotate.service", Kind: "unit", State: "failed"}, {ID: "unit:logrotate.timer", Kind: "unit", State: "waiting"},
			{ID: "process:node@40123", Kind: "process", Listens: []graph.Listen{on("127.0.0.1", 40123, "tcp", "loopback", "")}},
			{ID: "external:192.0.2.1:443", Kind: "external"},
		},
		Edges:    []graph.Edge{edge("unit:bot.service", "connects_to", "external:192.0.2.1:443"), edge("unit:logrotate.timer", "triggers", "unit:logrotate.service")},
		Problems: []check.Problem{{Code: "unit_failed", Node: "unit:logrotate.service"}},
	}
	c := Compare(report.Report{Problems: []check.Problem{}}, after)
	if len(c.Added) != 1 || c.Added[0].ID != "unit:bot.service" || len(c.Found) != 1 {
		t.Errorf("+%+v, %+v", c.Added, c.Found)
	}
}
