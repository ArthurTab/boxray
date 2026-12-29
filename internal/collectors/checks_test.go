package collectors

import (
	"slices"
	"testing"
	"time"

	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/graph"
)

func attributes(pairs ...string) map[string]string {
	m := map[string]string{}
	for i := 0; i < len(pairs); i += 2 {
		m[pairs[i]] = pairs[i+1]
	}
	return m
}

// on is a port that listens on all addresses.
func on(port uint16) []graph.Listen {
	return []graph.Listen{{Address: "*", Port: port, Protocol: "tcp", Reach: "any"}}
}

func behind(port uint16, firewall string) []graph.Listen {
	l := on(port)
	l[0].Firewall = firewall
	return l
}

func locally(port uint16) []graph.Listen {
	return []graph.Listen{{Address: "127.0.0.1", Port: port, Protocol: "tcp", Reach: "loopback"}}
}

func route(from, to, collector string) []graph.Edge {
	return []graph.Edge{{From: from, To: to, Kind: "routes_to", Evidence: []graph.Evidence{{Collector: collector}}}}
}

var scannedAt = time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)

// All checks run on each of these, so an empty want also means that no other
// collector sees a problem there.
var checkTests = []struct {
	name  string
	nodes []graph.Node
	edges []graph.Edge
	walls []graph.Firewall
	want  []string
}{
	{name: "an ordinary machine", nodes: []graph.Node{
		{ID: "unit:ssh.service", Kind: "unit", Name: "ssh.service", State: "running", Listens: on(22), Programs: []string{"sshd"}, Attributes: attributes("root_login", "key_only", "password_login", "no")},
		{ID: "unit:caddy.service", Kind: "unit", Name: "caddy.service", State: "running", Listens: append(on(443), locally(2019)...), Programs: []string{"caddy"}},
		{ID: "container:docker/web", Kind: "container", State: "running", Listens: locally(3000), Attributes: attributes("image", "web", "health", "healthy")},
		{ID: "unit:old.service", Kind: "unit", Name: "old.service", State: "dead"},
	}, edges: route("unit:caddy.service", "container:docker/web", "caddy")},

	// system
	{name: "a failed unit", nodes: []graph.Node{{ID: "unit:a", Kind: "unit", State: "failed"}}, want: []string{"unit_failed"}},
	{name: "a restarting unit", nodes: []graph.Node{{ID: "unit:a", Kind: "unit", State: "auto-restart"}}, want: []string{"unit_restarting"}},
	{name: "telnet", nodes: []graph.Node{{ID: "unit:a", Kind: "unit", Listens: on(23)}}, want: []string{"clear_text_login"}},
	{name: "telnet behind a firewall", nodes: []graph.Node{{ID: "unit:a", Kind: "unit", Listens: behind(23, "blocked")}}},
	{name: "started by hand", nodes: []graph.Node{
		{ID: "process:python3@8000", Kind: "process", Listens: locally(8000)},
		{ID: "unit:session-3.scope", Kind: "unit", Name: "session-3.scope", Listens: locally(8001), Programs: []string{"node"}},
	}, want: []string{"outside_service", "outside_service"}},
	{name: "without cgroups", nodes: []graph.Node{{ID: "process:nginx@80", Kind: "process", Listens: on(80)}}},
	{name: "pm2 as root", nodes: []graph.Node{
		{ID: "process:pm2/root/api", Kind: "process", Attributes: attributes("managed_by", "pm2")},
		{ID: "process:pm2/alice/api", Kind: "process", Attributes: attributes("managed_by", "pm2")},
	}, want: []string{"app_as_root"}},
}

func TestChecks(t *testing.T) {
	for _, tt := range checkTests {
		t.Run(tt.name, func(t *testing.T) {
			m := check.NewMachine(graph.Graph{Nodes: tt.nodes, Edges: tt.edges, Firewalls: tt.walls}, scannedAt, true)
			var found []check.Problem
			for _, c := range All() {
				if c, ok := c.(collector.Checker); ok {
					problems, ok := check.Run(m, c.Info().Name, c.Checks(), true)
					if !ok {
						t.Errorf("a check of %s crashed", c.Info().Name)
					}
					found = append(found, problems...)
				}
			}
			var got []string
			for _, p := range check.Sort(found) {
				got = append(got, p.Code)
			}
			slices.Sort(got)
			if !slices.Equal(got, tt.want) {
				t.Errorf("got %v, want %v", got, tt.want)
			}
		})
	}
}
