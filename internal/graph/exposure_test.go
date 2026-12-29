package graph

import (
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/fact"
)

func ufw(family, incoming string, rules ...fact.FirewallRule) fact.Firewall {
	return fact.Firewall{Tool: "ufw", Family: family, Active: true, Incoming: incoming, Rules: rules}
}

func TestExposure(t *testing.T) {
	allow := func(ports string) fact.FirewallRule { return fact.FirewallRule{Action: "allow", Ports: ports} }
	from := func(action, source string) fact.FirewallRule {
		return fact.FirewallRule{Action: action, Protocol: "tcp", Ports: "80", From: source}
	}
	on := func(iface string) fact.Fact {
		return fact.Listener{Endpoint: at("0.0.0.0", 80, ""), Protocol: "tcp", PID: 10, Interface: iface}
	}
	closed4, closed6 := ufw(ipv4, "deny"), ufw(ipv6, "deny")
	incomplete := closed4
	incomplete.Incomplete = true
	bypass := closed4
	bypass.Bypass = []string{"docker"}
	inactive := closed4
	inactive.Active = false
	other := closed4
	other.Tool = "other"
	vpn := fact.VPN{Tool: "tailscale", Interface: "tailscale0", Exempt: true}
	tail := fact.HostAddress{IP: "100.101.102.103", Interface: "tailscale0"}
	lan := fact.HostAddress{IP: "192.168.1.10", Interface: "eth0"}
	hostNet := fact.Container{ID: "c1", Name: "c1", Runtime: "docker", State: "running", PID: 10, HostNet: true}

	for _, tt := range []struct {
		name  string
		facts []fact.Fact
		want  string // "reach firewall interface" of the only port
	}{
		{"no firewall", []fact.Fact{listen("0.0.0.0", 80, "", 10)}, "any  "},
		{"loopback", []fact.Fact{listen("127.0.0.1", 80, "", 10), closed4}, "loopback  "},
		{"bound to loopback", []fact.Fact{on("lo"), closed4}, "loopback  lo"},
		{"bound to an interface", []fact.Fact{on("virbr0"), closed4}, "interface blocked virbr0"},
		{"private address", []fact.Fact{listen("192.168.1.10", 80, "", 10), lan, closed4}, "private blocked eth0"},
		{"public address", []fact.Fact{listen("192.0.2.4", 80, "", 10), ufw(ipv4, "deny", allow("80,443"))}, "public allowed "},
		{"inactive", []fact.Fact{listen("0.0.0.0", 80, "", 10), inactive}, "any  "},
		{"incomplete", []fact.Fact{listen("0.0.0.0", 80, "", 10), incomplete}, "any  "},
		{"range", []fact.Fact{listen("0.0.0.0", 80, "", 10), ufw(ipv4, "deny", allow("70:90"))}, "any allowed "},
		{"other port", []fact.Fact{listen("0.0.0.0", 80, "", 10), ufw(ipv4, "deny", allow("8080"))}, "any blocked "},
		{"other protocol", []fact.Fact{listen("0.0.0.0", 80, "", 10), ufw(ipv4, "deny", fact.FirewallRule{Action: "allow", Protocol: "udp"})}, "any blocked "},
		{"some sources only", []fact.Fact{listen("0.0.0.0", 80, "", 10), ufw(ipv4, "deny", from("allow", "10.0.0.0/8"))}, "any limited "},
		{"one source refused", []fact.Fact{listen("0.0.0.0", 80, "", 10), ufw(ipv4, "deny", from("deny", "192.0.2.9"), from("allow", ""))}, "any limited "},
		{"first match wins", []fact.Fact{listen("0.0.0.0", 80, "", 10), ufw(ipv4, "allow", from("reject", ""), from("allow", ""))}, "any blocked "},
		{"rate limit", []fact.Fact{listen("0.0.0.0", 80, "", 10), ufw(ipv4, "deny", from("limit", ""))}, "any allowed "},
		{"rule for another address", []fact.Fact{listen("192.168.1.10", 80, "", 10), ufw(ipv4, "deny", fact.FirewallRule{Action: "allow", To: "192.168.1.11"})}, "private blocked "},
		{"rule for an interface", []fact.Fact{listen("0.0.0.0", 80, "", 10), ufw(ipv4, "deny", fact.FirewallRule{Action: "allow", Interface: "eth0"})}, "any limited "},
		{"rule for another interface", []fact.Fact{on("virbr0"), ufw(ipv4, "deny", fact.FirewallRule{Action: "allow", Interface: "eth0"})}, "interface blocked virbr0"},
		{"both families agree", []fact.Fact{listen("*", 80, "", 10), closed4, closed6}, "any blocked "},
		{"both families differ", []fact.Fact{listen("*", 80, "", 10), closed4, ufw(ipv6, "allow")}, "any limited "},
		{"maybe one family", []fact.Fact{listen("::", 80, "", 10), closed4, ufw(ipv6, "allow")}, "any  "},
		{"one family unknown", []fact.Fact{listen("*", 80, "", 10), closed4}, "any  "},
		{"vpn before the firewall", []fact.Fact{listen("0.0.0.0", 80, "", 10), closed4, vpn}, "any limited "},
		{"vpn address", []fact.Fact{listen("100.101.102.103", 80, "", 10), closed4, vpn, tail}, "vpn  tailscale0"},
		{"published by docker", []fact.Fact{container("c1", 10, publish("0.0.0.0", 80, 80)), bypass}, "any bypassed "},
		{"published, not known to skip", []fact.Fact{container("c1", 10, publish("0.0.0.0", 80, 80)), closed4}, "any  "},
		{"published over IPv6", []fact.Fact{container("c1", 10, publish("::", 80, 80)), bypass, closed6}, "any  "},
		{"published on loopback", []fact.Fact{container("c1", 10, publish("127.0.0.1", 80, 80)), bypass}, "loopback  "},
		{"container on the host network", []fact.Fact{hostNet, inContainer(10, "web", "c1"), listen("0.0.0.0", 80, "", 10), bypass}, "any blocked "},
		{"rule for several interfaces", []fact.Fact{on("eth0"), ufw(ipv4, "deny", fact.FirewallRule{Action: "allow", Interface: "eth+"})}, "interface allowed eth0"},
		{"several interfaces, not bound", []fact.Fact{listen("0.0.0.0", 80, "", 10), ufw(ipv4, "deny", fact.FirewallRule{Action: "allow", Interface: "eth+"})}, "any limited "},
		{"other address with a vpn", []fact.Fact{listen("192.168.1.10", 80, "", 10), lan, closed4, vpn}, "private  eth0"},
		{"other interface with a vpn", []fact.Fact{on("virbr0"), closed4, vpn}, "interface blocked virbr0"},
		{"swarm ingress", []fact.Fact{dockerd, listen("0.0.0.0", 80, "", 5), bypass}, "any  "},
		{"port of tailscale", []fact.Fact{service(20, "tailscaled"), fact.Listener{Endpoint: at("0.0.0.0", 41641, ""), Protocol: "udp", PID: 20}, closed4, vpn}, "any  "},
		{"two firewalls", []fact.Fact{listen("0.0.0.0", 80, "", 10), closed4, other}, "any  "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			facts := tt.facts
			if !strings.Contains(tt.name, "container") && !strings.HasPrefix(tt.name, "published") {
				facts = append(facts, service(10, "app"))
			}
			g := build(t, facts)
			var got []string
			for _, n := range g.Nodes {
				for _, l := range n.Listens {
					got = append(got, l.Reach+" "+l.Firewall+" "+l.Interface)
				}
			}
			if len(got) != 1 || got[0] != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if warned := len(g.Diagnostics) > 0; warned != (tt.name == "two firewalls") {
				t.Errorf("diagnostics: %+v", g.Diagnostics)
			}
		})
	}
}

func TestDeployments(t *testing.T) {
	in := func(id, resource string) []fact.Fact {
		return []fact.Fact{
			fact.Container{ID: id, Name: id, Runtime: "docker", State: "running", Project: "kcw0gk8"},
			fact.Deployment{At: inside(id), By: "coolify", Project: "acme", Resource: resource},
		}
	}
	g := build(t, append(in("c1", "shop"), in("c2", "db")...))
	attributes := map[string]map[string]string{}
	for _, n := range g.Nodes {
		attributes[n.ID] = n.Attributes
	}
	if got := attributes["container:docker/c1"]; got["resource"] != "shop" || got["managed_by"] != "coolify" {
		t.Errorf("container: %v", got)
	}
	if got := attributes["project:kcw0gk8"]; got["managed_project"] != "acme" || got["resource"] != "" {
		t.Errorf("project: %v", got)
	}
}

func TestThrough(t *testing.T) {
	tunnel := func(name string) fact.Fact {
		return fact.Route{By: app, Hosts: []string{"a.example.com"}, Through: name}
	}
	g := build(t, []fact.Fact{tunnel("tailscale_serve"), tunnel("cloudflare_tunnel"), tunnel("cloudflare_tunnel"), tunnel("")})
	if got := g.Nodes[0]; got.Kind != "domain" || got.Attributes["through"] != "cloudflare_tunnel,tailscale_serve" {
		t.Errorf("got %+v", got)
	}
}

func TestReachOfDomains(t *testing.T) {
	const host = "a.example.com"
	served := func(by fact.Ref, name, through string, on ...fact.Endpoint) fact.Fact {
		r := fact.Route{By: by, Hosts: []string{name}, Through: through, Listens: on}
		if name == "" {
			r.Hosts = nil
		}
		return r
	}
	to := func(f fact.Fact, port uint16) fact.Fact {
		r := f.(fact.Route)
		r.Upstreams = []fact.Endpoint{at("127.0.0.1", port, "")}
		return r
	}
	private, public, all := at("10.8.0.1", 443, ""), at("203.0.113.10", 443, ""), at("*", 443, "")
	inC1 := at("*", 443, "c1")
	for _, tt := range []struct {
		name  string
		facts []fact.Fact
		want  string
	}{
		{"vpn", []fact.Fact{served(caddy, host, "", private)}, "vpn"},
		{"public", []fact.Fact{served(caddy, host, "", public)}, "public"},
		{"everywhere", []fact.Fact{served(caddy, host, "", private, all)}, "any"},
		{"not known", []fact.Fact{served(caddy, host, "")}, ""},
		{"loopback", []fact.Fact{served(caddy, host, "", at("127.0.0.1", 443, ""))}, ""},
		{"loopback too", []fact.Fact{served(caddy, host, "", private, at("127.0.0.1", 443, ""))}, ""},
		{"local network", []fact.Fact{served(caddy, host, "", at("10.0.0.5", 443, ""))}, ""},
		{"public address of a vpn", []fact.Fact{served(caddy, host, "", at("198.51.100.7", 443, ""))}, "public"},
		{"any name elsewhere, same program", []fact.Fact{to(served(caddy, host, "", private), 8082), to(served(caddy, "", "", public), 8082)}, "public"},
		{"any name elsewhere, other program", []fact.Fact{to(served(caddy, host, "", private), 8082), to(served(caddy, "", "", public), 8083)}, "vpn"},
		{"any name, not known where", []fact.Fact{to(served(caddy, host, "", private), 8082), to(served(caddy, "", ""), 8082)}, ""},
		{"pattern elsewhere", []fact.Fact{served(caddy, host, "", private), served(caddy, "a.*", "", public)}, "public"},
		{"star elsewhere", []fact.Fact{served(caddy, host, "", private), served(caddy, "*", "", public)}, "public"},
		{"through itself", []fact.Fact{served(caddy, host, "", private), service(20, "caddy"), listen("10.8.0.1", 443, "", 20), route(caddy, "", private)}, ""},
		{"tunnel without known routes", []fact.Fact{served(caddy, host, "", private), service(30, "newt")}, ""},
		{"public with such a tunnel", []fact.Fact{served(caddy, host, "", public), service(30, "newt")}, "public"},
		{"tunnel for another domain", []fact.Fact{served(caddy, host, "", private), service(30, "cloudflared"),
			served(fact.Ref{Kind: fact.RefUnit, ID: "cloudflared.service"}, "b.example.com", "cloudflare_tunnel")}, "vpn"},
		{"two routes", []fact.Fact{served(caddy, host, "", private), served(caddy, host, "", public)}, "public"},
		{"two routes, one not known", []fact.Fact{served(caddy, host, "", private), served(app, host, "")}, ""},
		{"tunnel too", []fact.Fact{served(caddy, host, "", private), served(app, host, "cloudflare_tunnel")}, ""},
		{"wildcard elsewhere", []fact.Fact{served(caddy, host, "", private), served(caddy, "*.example.com", "", public)}, "public"},
		{"wildcard not known", []fact.Fact{served(caddy, host, "", private), served(caddy, "*.example.com", "")}, ""},
		{"behind another proxy", []fact.Fact{
			served(caddy, host, "", private), service(20, "caddy"), listen("10.8.0.1", 443, "", 20), route(app, "", private),
		}, ""},
		{"published to the vpn", []fact.Fact{container("c1", 10, publish("10.8.0.1", 443, 443)), served(inside("c1"), host, "", inC1)}, "vpn"},
		{"published to all", []fact.Fact{container("c1", 10, publish("0.0.0.0", 443, 443)), served(inside("c1"), host, "", inC1)}, "any"},
		{"not published", []fact.Fact{container("c1", 10, nil), served(inside("c1"), host, "", inC1)}, ""},
		{"address in a container", []fact.Fact{container("c1", 10, publish("10.8.0.1", 443, 443)), served(inside("c1"), host, "", at("172.17.0.2", 443, "c1"))}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := build(t, append(tt.facts, fact.VPN{Tool: "wireguard", Interface: "wg0"},
				fact.HostAddress{IP: "10.8.0.1", Interface: "wg0"}, fact.HostAddress{IP: "198.51.100.7", Interface: "wg0"}, fact.HostAddress{IP: "10.0.0.5", Interface: "eth0"}, fact.HostAddress{IP: "203.0.113.10", Interface: "eth0"}))
			for _, n := range g.Nodes {
				if n.ID == "domain:"+host && n.Attributes["reach"] != tt.want {
					t.Errorf("got %q, want %q", n.Attributes["reach"], tt.want)
				}
			}
		})
	}
}

func TestUnsure(t *testing.T) {
	wall := fact.Firewall{Tool: "ufw", Family: "ipv4", Active: true, Incoming: "deny"}
	facts := []fact.Fact{container("c1", 10, publish("0.0.0.0", 8080, 80))}
	for name, tt := range map[string]struct {
		facts  []fact.Fact
		unsure bool
	}{
		"no firewall":      {facts, false},
		"may go around it": {append(facts, wall), true},
		"known to do so":   {append(facts, fact.Firewall{Tool: "ufw", Family: "ipv4", Active: true, Incoming: "deny", Bypass: []string{"docker"}}), false},
		"off":              {append(facts, fact.Firewall{Tool: "ufw", Family: "ipv4"}), false},
	} {
		for _, n := range build(t, tt.facts).Nodes {
			if l := n.Listens[0]; l.Unsure != tt.unsure || l.Inside != 80 {
				t.Errorf("%s: %+v", name, l)
			}
		}
	}
}

func TestPortsOfDocker(t *testing.T) {
	wall := fact.Firewall{Tool: "ufw", Family: "ipv4", Active: true, Incoming: "deny"}
	g := build(t, []fact.Fact{
		fact.Process{PID: 5, Name: "dockerd", Unit: "docker.service"}, wall,
		fact.Listener{Endpoint: fact.Endpoint{Host: "0.0.0.0", Port: 2375}, Protocol: "tcp", PID: 5},
		fact.Listener{Endpoint: fact.Endpoint{Host: "0.0.0.0", Port: 8080}, Protocol: "tcp", PID: 5}, // a service of Swarm
	})
	if l := g.Nodes[0].Listens; len(l) != 2 || l[0].Firewall != blocked || l[1].Firewall != "" {
		t.Errorf("%+v", l)
	}
}
