package graph

import (
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/fact"
)

// Short constructors: v is a Vantage, "" for the machine.
func at(host string, port uint16, v string) fact.Endpoint {
	return fact.Endpoint{Host: host, Port: port, Vantage: v}
}
func listen(host string, port uint16, v string, pid int) fact.Fact {
	return fact.Listener{Endpoint: at(host, port, v), Protocol: "tcp", PID: pid}
}
func connect(local, remote fact.Endpoint, pid int) fact.Fact {
	return fact.Connection{Local: local, Remote: remote, Protocol: "tcp", PID: pid}
}
func service(pid int, name string) fact.Fact {
	return fact.Process{PID: pid, PPID: 1, Name: name, Unit: name + ".service"}
}
func inContainer(pid int, name, id string) fact.Fact {
	return fact.Process{PID: pid, PPID: 1, Name: name, ContainerID: id}
}
func container(id string, pid int, ports []fact.PortMapping, networks ...fact.Network) fact.Fact {
	return fact.Container{ID: id, Name: id, Image: "img", Runtime: "docker", State: "running", PID: pid, Ports: ports, Networks: networks}
}
func publish(hostIP string, outside, inside uint16) []fact.PortMapping {
	return []fact.PortMapping{{HostIP: hostIP, HostPort: outside, ContainerPort: inside, Protocol: "tcp"}}
}
func network(name, ip string, aliases ...string) fact.Network {
	return fact.Network{Name: name, IP: ip, Aliases: aliases}
}
func route(by fact.Ref, host string, to ...fact.Endpoint) fact.Fact {
	r := fact.Route{By: by, Upstreams: to}
	if host != "" {
		r.Hosts = []string{host}
	}
	return r
}

func depends(from fact.Ref, protocol string, to fact.Endpoint) fact.Fact {
	return fact.Dependency{From: from, To: to, Protocol: protocol, Via: "URL"}
}

var (
	app      = fact.Ref{Kind: fact.RefUnit, ID: "app.service"}
	caddy    = fact.Ref{Kind: fact.RefUnit, ID: "caddy.service"}
	hostname = fact.HostAddress{IP: "192.168.1.10"}
	dockerd  = fact.Process{PID: 5, PPID: 1, Name: "dockerd", Unit: "docker.service"}
)

func inside(id string) fact.Ref { return fact.Ref{Kind: fact.RefContainer, ID: id} }

// build runs the facts in several orders, and fails if the order matters.
func build(t *testing.T, facts []fact.Fact) Graph {
	t.Helper()
	g := Build([]Source{{"test", facts}}, "pi", false)
	for range 5 {
		shuffled := slices.Clone(facts)
		rand.Shuffle(len(shuffled), func(i, j int) { shuffled[i], shuffled[j] = shuffled[j], shuffled[i] })
		if other := Build([]Source{{"test", shuffled}}, "pi", false); !reflect.DeepEqual(g, other) {
			t.Fatalf("the order of facts changes the result:\n%+v\n%+v", g, other)
		}
	}
	return g
}

func TestLinks(t *testing.T) {
	for _, tt := range []struct {
		name  string
		facts []fact.Fact
		edges []string // without served_by
		diag  string   // code of the only diagnostic
	}{
		{"variables, on the host network and in a bridge", []fact.Fact{
			inContainer(20, "node", "app"), fact.Container{ID: "app", Name: "app", Runtime: "docker", PID: 20, HostNet: true},
			inContainer(30, "postgres", "db"), fact.Container{ID: "db", Name: "db", Runtime: "docker", PID: 30, HostNet: true}, listen("127.0.0.1", 5432, "", 30),
			container("api", 40, nil, network("n", "172.18.0.2")), container("cache", 50, nil, network("n", "172.18.0.3")),
			depends(inside("app"), "postgres", at("127.0.0.1", 5432, "")), connect(at("127.0.0.1", 50000, ""), at("127.0.0.1", 5432, ""), 20),
			depends(inside("api"), "redis", at("cache", 6379, "api")), depends(inside("api"), "smtp", at("mail.example.net", 25, "api")),
		}, []string{
			"container:docker/api|depends_on|container:docker/cache inferred",
			"container:docker/api|depends_on|external:mail.example.net:25 inferred",
			"container:docker/app|depends_on|container:docker/db observed",
		}, ""},

		{"variables that only name the program itself or a site", []fact.Fact{
			service(1, "caddy"), listen("*", 80, "", 1), service(2, "app"), listen("*", 3000, "", 2), service(3, "api"), listen("*", 4000, "", 3),
			route(caddy, "app.example.com", at("localhost", 3000, "")),
			depends(app, "http", at("app.example.com", 443, "")), depends(app, "http", at("localhost", 80, "")),
			depends(app, "http", at("localhost", 3000, "")), depends(app, "", at("localhost", 9999, "")),
			depends(app, "http", at("localhost", 4000, "")),
		}, []string{"unit:app.service|depends_on|unit:api.service inferred", "unit:caddy.service|routes_to|unit:app.service declared"}, ""},

		{"connection of a process that is not known", []fact.Fact{
			container("a", 20, nil, network("n", "172.18.0.2")), container("b", 30, nil, network("n", "172.18.0.3")),
			connect(at("172.18.0.2", 50000, "a"), at("172.18.0.3", 9090, "a"), 99), connect(at("127.0.0.1", 50000, ""), at("172.18.0.3", 9090, ""), 98),
		}, []string{"container:docker/a|connects_to|container:docker/b observed"}, ""},

		{"variables shared with the databases, one without a port", []fact.Fact{
			container("api", 10, nil, network("n", "172.18.0.2")), container("db", 20, nil, network("n", "172.18.0.3")), container("web", 30, nil, network("n", "172.18.0.4")),
			fact.Datastore{At: inside("db"), Engine: "postgres"},
			depends(inside("db"), "redis", at("web", 6379, "db")), depends(inside("api"), "", at("db", 0, "api")), depends(inside("api"), "", at("web", 0, "api")),
			connect(at("172.18.0.2", 50000, "api"), at("172.18.0.3", 5432, "api"), 0), connect(at("172.18.0.2", 50001, "api"), at("198.51.100.1", 443, "api"), 0),
		}, []string{"container:docker/api|depends_on|container:docker/db observed"}, ""},

		{"container on the network of another, without a socket", []fact.Fact{
			container("vpn", 10, nil, network("n", "172.18.0.2")), container("redis", 20, nil, network("n", "172.18.0.3")),
			fact.Container{ID: "worker", Name: "worker", Runtime: "docker", PID: 30, NetOf: "vpn"},
			depends(inside("worker"), "redis", at("redis", 6379, "worker")), connect(at("172.18.0.2", 50000, "vpn"), at("172.18.0.3", 6379, "vpn"), 0),
		}, []string{"container:docker/worker|depends_on|container:docker/redis inferred"}, ""},

		{"the machine by its name", []fact.Fact{
			service(2, "app"), listen("*", 3000, "", 2), container("mqtt", 20, publish("0.0.0.0", 1883, 1883), network("n", "172.18.0.3")),
			depends(app, "mqtt", at("PI.local", 1883, "")),
		}, []string{"unit:app.service|depends_on|container:docker/mqtt inferred"}, ""},

		{"variable that leads nowhere", []fact.Fact{service(2, "app"), listen("*", 3000, "", 2), depends(app, "redis", at("localhost", 6379, ""))}, nil, "unresolved_value"},

		{"published port, through docker-proxy", []fact.Fact{
			service(1, "caddy"), dockerd, fact.Process{PID: 6, PPID: 5, Name: "docker-proxy", Unit: "docker.service"},
			listen("0.0.0.0", 3000, "", 6), listen("*", 8080, "web", 20), inContainer(20, "node", "web"),
			container("web", 20, publish("0.0.0.0", 3000, 8080), network("n", "172.18.0.2")),
			route(caddy, "app.example.com", at("localhost", 3000, "")),
			// caddy -> docker-proxy -> container, both ends of both connections
			connect(at("127.0.0.1", 50000, ""), at("127.0.0.1", 3000, ""), 1),
			connect(at("127.0.0.1", 3000, ""), at("127.0.0.1", 50000, ""), 6),
			connect(at("172.18.0.1", 50001, ""), at("172.18.0.2", 8080, ""), 6),
			connect(at("172.18.0.2", 8080, "web"), at("172.18.0.1", 50001, "web"), 20),
		}, []string{"unit:caddy.service|routes_to|container:docker/web observed"}, ""},

		{"every way to write the machine itself", []fact.Fact{
			service(1, "caddy"), service(2, "app"), listen("*", 3000, "", 2),
			route(caddy, "", at("127.0.0.1", 3000, ""), at("::1", 3000, ""), at("::ffff:127.0.0.1", 3000, ""), at("0.0.0.0", 3000, ""), at("LOCALHOST", 3000, "")),
		}, []string{"unit:caddy.service|routes_to|unit:app.service declared"}, ""},

		{"host network container", []fact.Fact{
			service(1, "caddy"), inContainer(20, "node", "app"), listen("::", 3000, "", 20),
			fact.Container{ID: "app", Name: "app", Runtime: "docker", PID: 20, HostNet: true, Networks: []fact.Network{{Name: "host"}}},
			route(caddy, "", at("localhost", 3000, "")),
		}, []string{"unit:caddy.service|routes_to|container:docker/app declared"}, ""},

		{"name on a shared network, not on another", []fact.Fact{
			container("proxy", 10, nil, network("a", "172.18.0.2")), inContainer(10, "caddy", "proxy"),
			container("web", 20, nil, network("a", "172.18.0.3", "web")), container("other", 30, nil, network("b", "172.19.0.3", "web")),
			route(inside("proxy"), "", at("web", 80, "proxy")),
		}, []string{"container:docker/proxy|routes_to|container:docker/web declared"}, ""},

		{"replicas behind one name", []fact.Fact{
			container("proxy", 10, nil, network("a", "172.18.0.2")),
			container("web-1", 20, nil, network("a", "172.18.0.3", "web")), container("web-2", 30, nil, network("a", "172.18.0.4", "web")),
			route(inside("proxy"), "", at("web", 80, "proxy")),
		}, []string{"container:docker/proxy|routes_to|container:docker/web-1 declared", "container:docker/proxy|routes_to|container:docker/web-2 declared"}, ""},

		{"same address on two networks: shared one wins", []fact.Fact{
			container("proxy", 10, nil, network("a", "172.18.0.2")),
			container("near", 20, nil, network("a", "172.18.0.3")), container("far", 30, nil, network("b", "172.18.0.3")),
			route(inside("proxy"), "", at("172.18.0.3", 80, "proxy")),
		}, []string{"container:docker/proxy|routes_to|container:docker/near declared"}, ""},

		{"same address on two networks, from the machine", []fact.Fact{
			container("near", 20, nil, network("a", "172.18.0.3")), container("far", 30, nil, network("b", "172.18.0.3")),
			route(caddy, "", at("172.18.0.3", 80, "")),
		}, nil, "ambiguous_endpoint"},

		{"address of the machine, from a container", []fact.Fact{
			hostname, container("proxy", 10, nil, network("a", "172.18.0.2")), service(2, "app"), listen("0.0.0.0", 8123, "", 2),
			container("web", 20, publish("0.0.0.0", 3000, 80), network("b", "172.19.0.3")),
			route(inside("proxy"), "", at("192.168.1.10", 8123, "proxy"), at("host.docker.internal", 3000, "proxy")),
		}, []string{"container:docker/proxy|routes_to|container:docker/web declared", "container:docker/proxy|routes_to|unit:app.service declared"}, ""},

		{"port published on loopback, another service on the LAN address", []fact.Fact{
			hostname, service(2, "app"), dockerd, listen("192.168.1.10", 3000, "", 2), listen("127.0.0.1", 3000, "", 5),
			container("web", 20, publish("127.0.0.1", 3000, 80)),
			route(caddy, "", at("192.168.1.10", 3000, "")),
		}, []string{"unit:caddy.service|routes_to|unit:app.service declared"}, ""},

		{"localhost with two owners", []fact.Fact{
			service(2, "app"), service(3, "old"), listen("127.0.0.1", 3000, "", 2), listen("::1", 3000, "", 3),
			route(caddy, "", at("localhost", 3000, "")),
		}, nil, "ambiguous_endpoint"},

		{"hidden owner", []fact.Fact{
			listen("0.0.0.0", 3000, "", 0), route(caddy, "", at("localhost", 3000, "")),
		}, nil, "unresolved_value"},

		{"external upstream", []fact.Fact{
			route(caddy, "", at("api.example.net", 443, ""), at("2001:db8::1", 443, "")),
		}, []string{"unit:caddy.service|routes_to|external:[2001:db8::1]:443 declared", "unit:caddy.service|routes_to|external:api.example.net:443 declared"}, ""},

		{"proxy to itself", []fact.Fact{
			service(1, "caddy"), listen("*", 80, "", 1), route(caddy, "", at("localhost", 80, "")),
		}, nil, ""},

		{"connection between containers, DNS of Docker ignored", []fact.Fact{
			dockerd, inContainer(20, "node", "web"), inContainer(30, "postgres", "db"),
			container("web", 20, nil, network("a", "172.18.0.2")), container("db", 30, nil, network("a", "172.18.0.3")),
			listen("*", 5432, "db", 30), listen("127.0.0.11", 40000, "web", 5), listen("127.0.0.11", 40001, "web", 0),
			connect(at("172.18.0.2", 50000, "web"), at("172.18.0.3", 5432, "web"), 20),
			connect(at("::ffff:172.18.0.3", 5432, "db"), at("::ffff:172.18.0.2", 50000, "db"), 30),
		}, []string{"container:docker/web|connects_to|container:docker/db observed"}, ""},

		{"one server, reached over IPv4 and IPv4 inside IPv6", []fact.Fact{
			service(1, "app"),
			connect(at("192.168.1.10", 50000, ""), at("198.51.100.7", 443, ""), 1),
			connect(at("::ffff:192.168.1.10", 50001, ""), at("::ffff:198.51.100.7", 443, ""), 1),
		}, []string{"unit:app.service|connects_to|external:198.51.100.7:443 observed"}, ""},

		{"visitors and the scan itself are left out", []fact.Fact{
			service(1, "caddy"), service(2, "ssh"), listen("*", 443, "", 1), listen("*", 22, "", 2),
			connect(at("192.168.1.10", 443, ""), at("203.0.113.9", 50000, ""), 1),
			connect(at("192.168.1.10", 22, ""), at("192.168.1.99", 50001, ""), 2),
		}, nil, ""},

		{"TCP client on the port of a UDP listener", []fact.Fact{
			service(1, "app"), service(2, "db"), listen("127.0.0.1", 5432, "", 2),
			fact.Listener{Endpoint: at("0.0.0.0", 50000, ""), Protocol: "udp", PID: 1},
			connect(at("127.0.0.1", 50000, ""), at("127.0.0.1", 5432, ""), 1),
		}, []string{"unit:app.service|connects_to|unit:db.service observed"}, ""},

		{"cgroup that imitates an unknown container", []fact.Fact{
			inContainer(20, "nc", "feed"), listen("0.0.0.0", 3000, "", 20), route(caddy, "", at("localhost", 3000, "")),
		}, []string{"unit:caddy.service|routes_to|process:nc@3000 declared"}, "unresolved_value"},

		{"containers without cgroups", []fact.Fact{
			fact.Process{PID: 20, PPID: 1, Name: "sh"}, fact.Process{PID: 21, PPID: 20, Name: "node"},
			fact.Container{ID: "app", Name: "app", Runtime: "docker", PID: 20, HostNet: true},
			listen("*", 3000, "", 21), route(caddy, "", at("localhost", 3000, "")),
		}, []string{"unit:caddy.service|routes_to|container:docker/app declared"}, ""},
		{"names ignore case, and accept the network", []fact.Fact{
			container("proxy", 10, nil, network("app_default", "172.18.0.2")),
			container("Jellyfin", 20, nil, network("app_default", "172.18.0.3", "Jellyfin")), container("web", 30, nil, network("app_default", "172.18.0.4")),
			route(inside("proxy"), "", at("jellyfin", 80, "proxy"), at("web.app_default", 80, "proxy")),
		}, []string{"container:docker/proxy|routes_to|container:docker/Jellyfin declared", "container:docker/proxy|routes_to|container:docker/web declared"}, ""},

		{"stopped upstream is not a site", []fact.Fact{
			container("proxy", 10, nil, network("a", "172.18.0.2")), container("web", 0, nil, network("a", "", "web")),
			route(inside("proxy"), "", at("web", 80, "proxy")),
		}, nil, "unresolved_value"},

		{"docker compose run has no alias", []fact.Fact{
			container("proxy", 10, nil, network("a", "172.18.0.2")), container("web-1", 20, nil, network("a", "172.18.0.3", "web")),
			fact.Container{ID: "run", Name: "web-run-1", Service: "web", Runtime: "docker", PID: 30, Networks: []fact.Network{network("a", "172.18.0.4")}},
			route(inside("proxy"), "", at("web", 80, "proxy")),
		}, []string{"container:docker/proxy|routes_to|container:docker/web-1 declared"}, ""},

		{"port held by systemd for a unit not started yet", []fact.Fact{
			fact.Process{PID: 1, Name: "systemd", Unit: "init.scope"}, listen("*", 9090, "", 1), route(caddy, "", at("localhost", 9090, "")),
		}, nil, "unresolved_value"},

		{"port held by dockerd for something unknown", []fact.Fact{
			dockerd, listen("*", 8080, "", 5), route(caddy, "", at("localhost", 8080, "")),
		}, nil, "unresolved_value"},

		{"container that listens on another port", []fact.Fact{
			container("proxy", 10, nil, network("a", "172.18.0.2")), container("web", 20, nil, network("a", "172.18.0.3", "web")), inContainer(20, "node", "web"),
			listen("*", 8080, "web", 20), route(inside("proxy"), "", at("web", 8081, "proxy")),
		}, []string{"container:docker/proxy|routes_to|container:docker/web declared"}, "unresolved_value"},

		{"connection to another port than the route", []fact.Fact{
			service(1, "caddy"), container("web", 20, nil, network("a", "172.18.0.3")), route(caddy, "", at("172.18.0.3", 80, "")),
			connect(at("172.18.0.1", 50000, ""), at("172.18.0.3", 9100, ""), 1),
		}, []string{"unit:caddy.service|connects_to|container:docker/web observed", "unit:caddy.service|routes_to|container:docker/web declared"}, ""},

		{"processes of undescribed containers are not merged", []fact.Fact{
			inContainer(20, "postgres", "x"), inContainer(30, "postgres", "y"), listen("*", 5432, "x", 20), listen("*", 5432, "y", 30),
			connect(at("10.0.0.1", 50000, "x"), at("1.1.1.1", 443, "x"), 20), connect(at("10.0.0.1", 50000, "y"), at("9.9.9.9", 443, "y"), 30),
		}, nil, "unresolved_value"},

		{"service on the port of a container keeps its connections", []fact.Fact{
			service(1, "app"), service(2, "db"), container("web", 20, publish("0.0.0.0", 3000, 80)),
			listen("0.0.0.0", 3000, "", 1), listen("127.0.0.1", 5432, "", 2), connect(at("127.0.0.1", 50000, ""), at("127.0.0.1", 5432, ""), 1),
		}, []string{"unit:app.service|connects_to|unit:db.service observed"}, ""},

		{"client on a temporary UDP port", []fact.Fact{
			fact.Process{PID: 9, PPID: 1, Name: "app"}, fact.Listener{Endpoint: at("0.0.0.0", 51234, ""), Protocol: "udp", PID: 9},
		}, nil, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := build(t, tt.facts)
			var edges []string
			for _, e := range g.Edges {
				edges = append(edges, e.ID+" "+e.Confidence)
				if len(e.Evidence) == 0 {
					t.Errorf("%s has no evidence", e.ID)
				}
			}
			edges = slices.DeleteFunc(edges, func(s string) bool { return strings.Contains(s, "served_by") })
			if !slices.Equal(edges, tt.edges) {
				t.Errorf("edges:\n got %q\nwant %q", edges, tt.edges)
			}
			code := ""
			for _, d := range g.Diagnostics {
				code += d.Code
			}
			if code != tt.diag {
				t.Errorf("diagnostics %+v, want %q", g.Diagnostics, tt.diag)
			}
			for _, n := range g.Nodes {
				if strings.Contains(n.ID, "203.0.113.9") || strings.Contains(n.ID, "feed") || strings.HasPrefix(n.ID, "process:app") {
					t.Errorf("unexpected node %s", n.ID)
				}
			}
		})
	}
}

// A VPN container and an application in its network. The facts name the shared
// namespace after either of them.
func TestSharedNamespace(t *testing.T) {
	for _, v := range []string{"vpn", "torrent"} {
		g := build(t, []fact.Fact{
			container("vpn", 10, publish("0.0.0.0", 9000, 8080), network("a", "172.18.0.2", "vpn")), inContainer(10, "openvpn", "vpn"),
			container("torrent", 20, nil), inContainer(20, "qbittorrent", "torrent"),
			container("proxy", 30, nil, network("a", "172.18.0.3")),
			listen("*", 8080, v, 20), listen("127.0.0.1", 8000, v, 10),
			route(inside("proxy"), "", at("vpn", 8080, "proxy")),
			route(caddy, "", at("localhost", 9000, "")),
			route(inside("torrent"), "", at("localhost", 8000, "torrent")),
		})
		var got []string
		for _, e := range g.Edges {
			got = append(got, e.ID)
		}
		want := []string{
			"container:docker/proxy|routes_to|container:docker/torrent",
			"container:docker/torrent|routes_to|container:docker/vpn",
			"unit:caddy.service|routes_to|container:docker/torrent",
		}
		if !slices.Equal(got, want) {
			t.Errorf("named after %s: got %q", v, got)
		}
	}
}

func TestNodes(t *testing.T) {
	facts := []fact.Fact{
		service(1, "caddy"), listen("*", 443, "", 1), listen("*", 80, "", 1),
		fact.Unit{Name: "caddy.service", State: "running"},
		fact.Unit{Name: "idle.service", State: "dead"},
		fact.Unit{Name: "stock.timer", State: "waiting", Triggers: []string{"idle.service"}},
		fact.Unit{Name: "caddy.socket", State: "listening", Triggers: []string{"caddy.service"}},
		fact.Container{ID: "1", Name: "app-web-1", Image: "web:1", Runtime: "docker", State: "exited", Project: "app", Labels: map[string]string{"x": "BOXRAY_TEST_SECRET"}},
		// A standalone server with a child, named after its lowest TCP port.
		fact.Process{PID: 50, PPID: 1, Name: "dev"}, fact.Process{PID: 51, PPID: 50, Name: "dev"},
		listen("127.0.0.1", 9000, "", 50), listen("127.0.0.1", 8000, "", 50),
		fact.Listener{Endpoint: at("0.0.0.0", 53, ""), Protocol: "udp", PID: 50},
		connect(at("127.0.0.1", 40000, ""), at("127.0.0.1", 443, ""), 51),
		fact.Process{PID: 60, PPID: 1, Name: "idle"},
		route(caddy, "static.example.com"),
	}
	g := build(t, facts)
	var got []string
	for _, n := range g.Nodes {
		got = append(got, strings.TrimSpace(fmt.Sprintf("%s %s %s", n.ID, n.State, n.Parent)))
	}
	want := []string{
		"container:docker/app-web-1 exited project:app", "domain:static.example.com", "process:dev@8000",
		"project:app", "unit:caddy.service running", "unit:caddy.socket listening",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if g.Pruned != 2 {
		t.Errorf("pruned %d, want 2", g.Pruned)
	}
	var edges []string
	for _, e := range g.Edges {
		edges = append(edges, e.ID)
	}
	if want := []string{"domain:static.example.com|served_by|unit:caddy.service", "process:dev@8000|connects_to|unit:caddy.service", "unit:caddy.socket|triggers|unit:caddy.service"}; !slices.Equal(edges, want) {
		t.Errorf("got  %q\nwant %q", edges, want)
	}
	if strings.Contains(fmt.Sprintf("%+v", g), "BOXRAY_TEST_SECRET") {
		t.Error("labels reached the graph")
	}
	if all := Build([]Source{{"test", facts}}, "pi", true); len(all.Nodes) != len(g.Nodes)+2 || all.Pruned != 0 {
		t.Errorf("keepAll: %d nodes, %d pruned", len(all.Nodes), all.Pruned)
	}
}

func TestDatastoresAndJobs(t *testing.T) {
	g := build(t, []fact.Fact{
		service(1, "postgresql"), fact.Datastore{At: fact.Ref{Kind: fact.RefUnit, ID: "postgresql.service"}, Engine: "postgres"},
		container("all", 20, nil), fact.Datastore{At: inside("all"), Engine: "redis"}, fact.Datastore{At: inside("all"), Engine: "mysql"},
		inContainer(30, "redis-server", "unknown"), fact.Datastore{At: inside("unknown"), Engine: "redis"},
		fact.Job{Name: "backup", Schedule: "0 3 * * *", User: "root", Program: "backup", Source: "/etc/crontab"},
	})
	var got []string
	for _, n := range g.Nodes {
		got = append(got, fmt.Sprint(n.ID, n.Attributes))
	}
	want := []string{"container:docker/allmap[datastore:mysql,redis image:img]", "job:/etc/crontab#backupmap[schedule:0 3 * * * user:root]", "unit:postgresql.servicemap[datastore:postgres]"}
	if !slices.Equal(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// A local user can open many sockets on one port, and run something that claims
// to be a proxy. This takes minutes if each upstream scans them all.
func TestManyListeners(t *testing.T) {
	facts := []fact.Fact{fact.Process{PID: 1, PPID: 0, Name: "a"}}
	var upstreams []fact.Endpoint
	for i := range 20_000 {
		facts = append(facts,
			fact.Process{PID: i + 2, PPID: 1, Name: "a"},
			fact.Listener{Endpoint: fact.Endpoint{Host: fmt.Sprintf("127.0.%d.%d", i/250, i%250+1), Port: 9000}, Protocol: "tcp", PID: i + 2})
		upstreams = append(upstreams, fact.Endpoint{Host: "localhost", Port: 9000})
	}
	facts = append(facts, fact.Route{By: fact.Ref{Kind: fact.RefProcess, ID: "1"}, Upstreams: upstreams})
	if g := Build([]Source{{Collector: "x", Facts: facts}}, "pi", false); len(g.Nodes) != 2 { // PID 1, and the others together
		t.Errorf("got %d nodes", len(g.Nodes))
	}
}

func TestKeptUnits(t *testing.T) {
	g := build(t, []fact.Fact{
		fact.Unit{Name: "bot.service", State: "failed", Path: "/etc/systemd/system/bot.service"},
		fact.Unit{Name: "wg-quick@wg0.service", State: "exited", Path: "/usr/lib/systemd/system/wg-quick@.service"},
		fact.Unit{Name: "fail2ban.service", State: "dead"},
		fact.Unit{Name: "crowdsec-firewall-bouncer.service", State: "running", Path: "/usr/lib/systemd/system/crowdsec-firewall-bouncer.service"},
		fact.Unit{Name: "dbus.service", State: "running", Path: "/usr/lib/systemd/system/dbus.service"},
	})
	if len(g.Nodes) != 3 || g.Pruned != 2 {
		t.Errorf("got %+v", g.Nodes)
	}
}

func TestHiddenListener(t *testing.T) {
	g := build(t, []fact.Fact{service(1, "caddy"), listen("*", 3000, "", 0), route(caddy, "", at("localhost", 3000, ""))})
	if len(g.Diagnostics) != 1 || !strings.Contains(g.Diagnostics[0].Message, "--sudo") {
		t.Errorf("got %+v", g.Diagnostics)
	}
}

func TestPruneKeepsWhatIsNeeded(t *testing.T) {
	g := Build([]Source{{"systemd", []fact.Fact{
		fact.Unit{Name: "stock.service", State: "failed"},
		fact.Unit{Name: "other.service", State: "running"},
		fact.Process{PID: 7, Name: "otherd", Unit: "other.service"},
		fact.Process{PID: 8, Name: "bash", Unit: "session-3.scope"},
	}}}, "pi", true)
	if len(g.Nodes) != 2 || !slices.Equal(g.Nodes[0].Programs, []string{"otherd"}) {
		t.Fatalf("everything: %+v", g.Nodes)
	}
	g = g.Prune([]string{"unit:stock.service"})
	if len(g.Nodes) != 1 || g.Nodes[0].Name != "stock.service" || g.Pruned != 1 {
		t.Errorf("pruned: %+v, %d", g.Nodes, g.Pruned)
	}
}

func TestCustomUnits(t *testing.T) {
	nodes := byID(build(t, []fact.Fact{
		fact.Unit{Name: "bot.service", State: "running", Path: "/etc/systemd/system/bot.service"},
		fact.Unit{Name: "fail2ban.service", State: "running", Path: "/usr/lib/systemd/system/fail2ban.service"},
	}))
	if nodes["unit:bot.service"].Attributes["custom"] != "yes" || nodes["unit:fail2ban.service"].Attributes["custom"] != "" {
		t.Errorf("%+v", nodes)
	}
}
