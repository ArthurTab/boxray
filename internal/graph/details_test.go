package graph

import (
	"testing"
	"time"

	"github.com/ArthurTab/boxray/internal/fact"
)

func byID(g Graph) map[string]Node {
	nodes := map[string]Node{}
	for _, n := range g.Nodes {
		nodes[n.ID] = n
	}
	return nodes
}

func TestUnixSockets(t *testing.T) {
	php := fact.Ref{Kind: fact.RefUnit, ID: "php-fpm.service"}
	socket := fact.Endpoint{Socket: "/run/php.sock"}
	g := build(t, []fact.Fact{
		route(caddy, "app.example.com", socket), fact.UnixSocket{At: php, Path: "/run/php.sock"},
		// The same path in a container is another socket, even on the network of the machine.
		fact.Container{ID: "a", Name: "a", Runtime: "docker", PID: 10, HostNet: true}, fact.UnixSocket{At: inside("a"), Path: "/run/php.sock"},
		route(caddy, "other.example.com", fact.Endpoint{Socket: "/run/unknown.sock"}),
	})
	routes := 0
	for _, e := range g.Edges {
		if e.Kind == routesTo {
			routes++
			if e.To != "unit:php-fpm.service" || e.Evidence[0].Detail != "unix:/run/php.sock" {
				t.Errorf("got %+v", e)
			}
		}
	}
	if routes != 1 || len(g.Diagnostics) != 0 {
		t.Errorf("%d routes, %+v", routes, g.Diagnostics)
	}
}

func TestCertificates(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2027, 1, n, 0, 0, 0, 0, time.UTC) }
	funnel := fact.Route{By: caddy, Hosts: []string{"t.example.com"}, Through: "cloudflare_tunnel"}
	nodes := byID(build(t, []fact.Fact{
		route(caddy, "a.example.com"), route(caddy, "b.example.com"), route(caddy, "x.b.example.com"), funnel,
		fact.Certificate{Names: []string{"*.example.com"}, NotAfter: day(9), Tool: "acme.sh"},
		fact.Certificate{Names: []string{"A.example.com"}, NotAfter: day(3), Tool: "certbot"},
		fact.Certificate{Names: []string{"a.example.com"}, NotBefore: day(1), NotAfter: day(5), Tool: "certbot"},
		fact.Certificate{Names: []string{"a.example.com", "b.example.com"}, NotAfter: day(30), Tool: "acme.sh", User: "bob"},
		fact.Certificate{Names: []string{"alone.example.com"}, NotAfter: day(5), Tool: "certbot"},
	}))
	for id, want := range map[string]string{
		"domain:a.example.com": "2027-01-05T00:00:00Z", "domain:b.example.com": "2027-01-09T00:00:00Z",
		"domain:x.b.example.com": "", "domain:t.example.com": "",
	} {
		if got := nodes[id].Attributes["certificate_expires"]; got != want {
			t.Errorf("%s: got %q, want %q", id, got, want)
		}
	}
	if got := nodes["domain:a.example.com"].Attributes["certificate_issued"]; got != "2027-01-01T00:00:00Z" {
		t.Errorf("issued: %q", got)
	}
	if _, ok := nodes["domain:alone.example.com"]; ok {
		t.Error("a certificate made a site")
	}
}

func TestCertificateOwners(t *testing.T) {
	day := func(n int) time.Time { return time.Date(2027, 1, n, 0, 0, 0, 0, time.UTC) }
	names := []string{"a.example.com"}
	root := fact.Certificate{Names: []string{"*.example.com"}, NotAfter: day(3), Tool: "certbot"}
	isolated := fact.Certificate{Names: names, NotAfter: day(9), Tool: "caddy", Isolated: true}
	user := fact.Certificate{Names: names, NotAfter: day(30), Tool: "acme.sh", User: "bob"}
	unsure := fact.Certificate{Names: names, Tool: "caddy", Isolated: true}
	for _, tt := range []struct {
		facts []fact.Fact
		want  string
	}{
		{[]fact.Fact{root, isolated, user}, "certbot"},
		{[]fact.Fact{isolated, user}, "caddy"},
		{[]fact.Fact{user}, "acme.sh"},
		{[]fact.Fact{unsure, user}, ""},
	} {
		got := byID(build(t, append(tt.facts, route(caddy, "a.example.com"))))["domain:a.example.com"].Attributes["certificate_by"]
		if got != tt.want {
			t.Errorf("got %q, want %q", got, tt.want)
		}
	}
}

func TestDetailsAndGuests(t *testing.T) {
	nfs := fact.Ref{Kind: fact.RefUnit, ID: "nfs-server.service"}
	nodes := byID(build(t, []fact.Fact{
		fact.Unit{Name: "nfs-server.service", State: "exited", Path: "/usr/lib/systemd/system/nfs-server.service"},
		fact.Detail{At: nfs, Name: fact.Shares, Values: []string{"/srv/b", "/srv/a"}}, fact.Detail{At: nfs, Name: fact.Shares, Values: []string{"/srv/a"}},
		fact.Detail{At: nfs, Name: "other", Values: []string{"x"}},
		fact.Guest{ID: "100", Name: "web", Type: "vm", Tool: "proxmox", State: "running"},
		fact.Process{PID: 10, PPID: 1, Name: "kvm", Guest: "vm/100"}, listen("127.0.0.1", 5900, "", 10),
		fact.Job{Name: "restic", Schedule: "@daily", User: "root", Source: "/etc/crontab", Backup: "restic"},
		fact.Job{Name: "duck.sh", Schedule: "*/5 * * * *", User: "alice", Source: "/var/spool/cron/crontabs/alice", DDNS: "duckdns"},
	}))
	if a := nodes["unit:nfs-server.service"].Attributes; a["shares"] != "/srv/a,/srv/b" || len(a) != 1 {
		t.Errorf("got %v", a)
	}
	if n := nodes["guest:vm/100"]; n.Name != "web" || n.State != "running" || len(n.Listens) != 1 || n.Attributes["managed_by"] != "proxmox" {
		t.Errorf("got %+v", n)
	}
	if nodes["job:/etc/crontab#restic"].Attributes["backup"] != "restic" {
		t.Error("the job is not a backup")
	}
	if nodes["job:/var/spool/cron/crontabs/alice#duck.sh"].Attributes["ddns"] != "duckdns" {
		t.Error("the job does not update a domain")
	}
}

func TestApps(t *testing.T) {
	pm2 := "pm2-alice.service"
	proxy := fact.ProcessRef(31)
	nodes := byID(build(t, []fact.Fact{
		fact.Process{PID: 10, PPID: 1, User: "alice", Name: "PM2 v6.0.8: God", Unit: pm2},
		fact.Process{PID: 11, PPID: 10, User: "alice", Name: "node", Unit: pm2}, fact.Process{PID: 12, PPID: 11, User: "alice", Name: "node", Unit: pm2},
		fact.Process{PID: 13, PPID: 10, User: "alice", Name: "node", Unit: pm2},
		listen("0.0.0.0", 3000, "", 12), listen("0.0.0.0", 4000, "", 10),
		fact.App{PID: 11, User: "alice", Name: "api", By: "pm2"}, fact.App{PID: 13, User: "alice", Name: "worker", By: "pm2"},
		fact.Process{PID: 30, PPID: 1, Name: "supervisord", Unit: "supervisor.service"},
		fact.Process{PID: 31, PPID: 30, Name: "nginx", Unit: "supervisor.service"}, listen("0.0.0.0", 80, "", 31),
		route(proxy, "app.example.com", at("localhost", 3000, "")),
	}))
	if n := nodes["process:pm2/alice/api"]; len(n.Listens) != 1 || n.Attributes["managed_by"] != "pm2" {
		t.Errorf("got %+v", nodes)
	}
	if _, ok := nodes["process:pm2/alice/worker"]; !ok {
		t.Error("an application without a port is missing")
	}
	if n := nodes["unit:"+pm2]; len(n.Listens) != 1 || n.Listens[0].Port != 4000 {
		t.Errorf("got %+v", n)
	}
	// Without a name for it, the unit is all that is known.
	if n := nodes["unit:supervisor.service"]; len(n.Listens) != 1 {
		t.Errorf("got %+v", n)
	}
}
