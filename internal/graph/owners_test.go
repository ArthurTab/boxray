package graph

import (
	"slices"
	"testing"

	"github.com/ArthurTab/boxray/internal/fact"
)

// What users run without root can look like what root runs, on purpose or not.
func TestRootless(t *testing.T) {
	g := build(t, []fact.Fact{
		container("web", 10, publish("0.0.0.0", 80, 80)), inContainer(10, "nginx", "web"),
		fact.Process{PID: 20, PPID: 1, User: "alice", Name: "containerd-shim"},
		fact.Process{PID: 21, PPID: 20, Name: "nginx"},
		fact.Container{ID: "alice/web", User: "alice", Name: "web", Runtime: "docker", State: "running", PID: 21, Project: "alice/shop", Ports: append(publish("0.0.0.0", 8081, 80), publish("0.0.0.0", 3000, 80)...)},
		fact.Process{PID: 22, PPID: 1, User: "alice", Name: "rootlesskit"}, listen("0.0.0.0", 8081, "", 22),
		fact.Container{ID: "bob/forged", User: "bob", Name: "forged", Runtime: "docker", State: "running", PID: 30, Ports: publish("0.0.0.0", 3000, 80)},
		service(30, "app"), listen("0.0.0.0", 3000, "", 30),
		fact.Firewall{Tool: "ufw", Family: ipv4, Active: true, Incoming: "deny", Bypass: []string{"docker"}},
	})
	nodes := map[string]Node{}
	for _, n := range g.Nodes {
		nodes[n.ID] = n
	}
	if nodes["container:docker/alice/web"].Parent != "project:alice/shop" || nodes["container:docker/web"].Listens[0].Firewall != bypassed {
		t.Errorf("the containers were mixed up: %+v", nodes)
	}
	if l := nodes["unit:app.service"].Listens; len(l) != 1 {
		t.Errorf("a forged PID took the port of a service: %+v", nodes)
	}
	if l := nodes["container:docker/alice/web"].Listens; len(l) != 1 || l[0].Port != 8081 || l[0].Firewall != "" {
		t.Errorf("a port that a user opens does not go around the firewall, and others are not theirs: %+v", l)
	}
	if l := nodes["container:docker/bob/forged"].Listens; len(l) != 0 {
		t.Errorf("a user took the port of a service: %+v", l)
	}
}

func TestGuestProcess(t *testing.T) {
	g := build(t, []fact.Fact{
		fact.Process{PID: 10, PPID: 1, Name: "qemu-system-x86", Guest: "vm/web"}, listen("127.0.0.1", 5900, "", 10),
		connect(at("127.0.0.1", 40000, ""), at("127.0.0.1", 5900, ""), 20), service(20, "viewer"),
	})
	if !slices.ContainsFunc(g.Nodes, func(n Node) bool { return n.ID == "guest:vm/web" && len(n.Listens) == 1 }) {
		t.Errorf("no guest: %+v", g.Nodes)
	}
	if len(g.Edges) != 1 || g.Edges[0].To != "guest:vm/web" {
		t.Errorf("got %+v", g.Edges)
	}
}
