package graph

import (
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/fact"
)

// The machine of these tests has a VPN whose addresses are known, and another one.
var twoVPNs = []fact.Fact{
	fact.VPN{Tool: "wireguard", Interface: "wg0", By: fact.Ref{Kind: fact.RefUnit, ID: "wg-quick@wg0.service"}, Peers: "3"},
	fact.VPN{Tool: "openvpn", Interface: "tun0"},
	fact.HostAddress{IP: "10.8.0.1", Interface: "wg0", Network: "10.8.0.0/24"},
	fact.HostAddress{IP: "10.9.0.1", Interface: "tun0"},
	fact.HostAddress{IP: "203.0.113.10", Interface: "eth0", Network: "203.0.113.0/24"},
}

func TestLimitedPorts(t *testing.T) {
	allow := func(from, to, iface string) fact.FirewallRule {
		return fact.FirewallRule{Action: "allow", Ports: "22", From: from, To: to, Interface: iface}
	}
	all := listen("0.0.0.0", 22, "", 10)
	exempt := fact.VPN{Tool: "tailscale", Interface: "tailscale0", Exempt: true}
	many := make([]fact.FirewallRule, 0, 20)
	for i := range 20 {
		many = append(many, allow("192.0.2."+string(rune('a'+i)), "", ""), allow("192.0."+strings.Repeat("1", 1+i%2)+".0/24", "", ""))
	}
	for _, tt := range []struct {
		name  string
		facts []fact.Fact
		want  string // limited_to, then the VPNs that are linked
	}{
		{"interface", []fact.Fact{all, ufw(ipv4, "deny", allow("", "", "wg0"))}, "wg0 | wg0"},
		{"network of the vpn", []fact.Fact{all, ufw(ipv4, "deny", allow("10.8.0.0/24", "", ""))}, "wg0 | wg0"},
		{"one peer", []fact.Fact{all, ufw(ipv4, "deny", allow("10.8.0.7", "", ""))}, "wg0 | wg0"},
		{"address of the vpn", []fact.Fact{all, ufw(ipv4, "deny", allow("", "10.8.0.1", ""))}, "wg0 | wg0"},
		{"two vpns", []fact.Fact{all, ufw(ipv4, "deny", allow("", "", "wg0"), allow("", "", "tun0"))}, "tun0,wg0 | tun0,wg0"},
		{"vpn and a network", []fact.Fact{all, ufw(ipv4, "deny", allow("", "", "wg0"), allow("10.0.0.0/8", "", ""))}, "10.0.0.0/8,wg0 | wg0"},
		{"all private addresses", []fact.Fact{all, ufw(ipv4, "deny", allow("10.0.0.0/8", "", ""))}, "10.0.0.0/8,wg0 | wg0"},
		{"one address", []fact.Fact{all, ufw(ipv4, "deny", allow("198.51.100.7/32", "", ""))}, "198.51.100.7 | "},
		{"refused, then all", []fact.Fact{all, ufw(ipv4, "deny", fact.FirewallRule{Action: "deny", From: "192.0.2.1"}, allow("", "", ""))}, " | "},
		{"half of the Internet", []fact.Fact{all, ufw(ipv4, "deny", allow("0.0.0.0/1", "", ""), allow("128.0.0.0/1", "", ""))}, " | "},
		{"interface of the Internet", []fact.Fact{all, ufw(ipv4, "deny", allow("", "", "eth0"))}, " | "},
		{"allowed by default", []fact.Fact{all, ufw(ipv4, "allow", allow("", "", "wg0"), fact.FirewallRule{Action: "deny", From: "192.0.2.1"})}, " | "},
		{"not understood", []fact.Fact{all, ufw(ipv4, "deny", many...)}, " | "},
		{"vpn before the firewall", []fact.Fact{all, exempt, ufw(ipv4, "deny")}, "tailscale0 | tailscale0"},
		{"listens on the vpn", []fact.Fact{listen("10.8.0.1", 22, "", 10)}, "wg0 | wg0"},
		{"listens on the vpn, blocked", []fact.Fact{listen("10.8.0.1", 22, "", 10), ufw(ipv4, "deny")}, " | "},
		{"also open", []fact.Fact{listen("10.8.0.1", 22, "", 10), listen("203.0.113.10", 22, "", 10)}, "wg0 | "},
		{"open", []fact.Fact{all}, " | "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := build(t, append(append([]fact.Fact{service(10, "app")}, twoVPNs...), tt.facts...))
			var limits []string
			for _, l := range byID(g)["unit:app.service"].Listens {
				limits = append(limits, l.LimitedTo...)
			}
			if got := strings.Join(limits, ",") + " | " + strings.Join(accessTo(g, "unit:app.service"), ","); got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// accessTo returns the interfaces of the VPNs that give access to a node.
func accessTo(g Graph, id string) (vpns []string) {
	for _, e := range g.Edges {
		if e.Kind == givesAccess && e.To == id {
			vpns = append(vpns, strings.TrimPrefix(e.From, "vpn:"))
		}
	}
	return vpns
}

func TestLimitedSites(t *testing.T) {
	const host = "a.example.com"
	served := func(from []string, on ...string) fact.Fact {
		r := fact.Route{By: caddy, Hosts: []string{host}, From: from}
		for _, ip := range on {
			r.Listens = append(r.Listens, at(ip, 443, ""))
		}
		return r
	}
	web := []fact.FirewallRule{{Action: "allow", Protocol: "tcp", Ports: "443", Interface: "wg0"}}
	http3 := fact.Listener{Endpoint: at("0.0.0.0", 443, ""), Protocol: "udp", PID: 10}
	for _, tt := range []struct {
		name  string
		facts []fact.Fact
		want  string // reach, limited_to, limited_by
	}{
		{"address", []fact.Fact{served(nil, "10.8.0.1")}, "vpn wg0 address"},
		{"firewall", []fact.Fact{served(nil, "0.0.0.0"), ufw(ipv4, "deny", web...)}, "any wg0 firewall"},
		{"firewall, but not for HTTP/3", []fact.Fact{served(nil, "0.0.0.0"), http3, service(10, "caddy"),
			ufw(ipv4, "deny", append(web, fact.FirewallRule{Action: "allow", Protocol: "udp", Ports: "443"})...)}, "any  "},
		{"proxy", []fact.Fact{served([]string{"10.8.0.0/24", "127.0.0.1"}, "0.0.0.0")}, "any wg0 proxy"},
		{"proxy, address not known", []fact.Fact{served([]string{"10.8.0.0/24"})}, " wg0 proxy"},
		{"proxy, other network", []fact.Fact{served([]string{"192.168.0.0/16"}, "0.0.0.0")}, "any 192.168.0.0/16 proxy"},
		{"proxy, one route is open", []fact.Fact{served([]string{"10.8.0.0/24"}, "0.0.0.0"), served(nil, "0.0.0.0")}, "any  "},
		{"proxy, and a redirection for all", []fact.Fact{served([]string{"10.8.0.0/24"}, "10.8.0.1"), served([]string{}, "0.0.0.0")}, "vpn wg0 address"},
		{"proxy, inside a wildcard that refuses", []fact.Fact{served([]string{"10.8.0.7"}, "0.0.0.0"),
			fact.Route{By: caddy, Hosts: []string{"*.example.com"}, From: []string{}, Listens: []fact.Endpoint{at("0.0.0.0", 443, "")}}}, "any wg0 proxy"},
		{"only a redirection", []fact.Fact{served([]string{}, "0.0.0.0")}, "any  "},
		{"proxy, only the machine", []fact.Fact{served([]string{"127.0.0.1"}, "0.0.0.0")}, "any  "},
		{"proxy and firewall differ", []fact.Fact{served(nil, "10.8.0.1"), served([]string{"10.9.0.4"}, "0.0.0.0")}, "any 10.9.0.4,wg0 address,proxy"},
		{"proxy, tunnel without known routes", []fact.Fact{served([]string{"10.8.0.0/24"}, "0.0.0.0"), service(30, "newt")}, "any  "},
		{"open", []fact.Fact{served(nil, "0.0.0.0")}, "any  "},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := build(t, append(append([]fact.Fact{}, twoVPNs...), tt.facts...))
			a := byID(g)["domain:"+host].Attributes
			if got := a["reach"] + " " + a["limited_to"] + " " + a["limited_by"]; got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
			if linked := len(accessTo(g, "domain:"+host)) > 0; linked != strings.Contains(a["limited_to"], "wg0") {
				t.Errorf("linked to a VPN: %v", linked)
			}
		})
	}
}

// What a proxy sees is not always the address of the visitor.
func TestProxyBehindSomething(t *testing.T) {
	box := func(user string, n ...fact.Network) fact.Container {
		return fact.Container{ID: "c1", Runtime: "docker", Name: "proxy", State: "running", User: user, Networks: n,
			Ports: []fact.PortMapping{{HostIP: "0.0.0.0", HostPort: 443, ContainerPort: 443, Protocol: "tcp"}}}
	}
	bridge := fact.Network{Name: "web", IP: "172.18.0.2"}
	inside := fact.Ref{Kind: fact.RefContainer, ID: "c1"}
	route := func(by fact.Ref, e fact.Endpoint, from ...string) fact.Route {
		return fact.Route{By: by, Hosts: []string{"a.example.com"}, From: from, Listens: []fact.Endpoint{e}}
	}
	for _, tt := range []struct {
		name  string
		facts []fact.Fact
		want  string
	}{
		{"container", []fact.Fact{box("", bridge), route(inside, at("*", 443, "c1"), "10.8.0.0/24")}, "wg0"},
		{"container that accepts its own network", []fact.Fact{box("", bridge), route(inside, at("*", 443, "c1"), "10.8.0.0/24", "172.16.0.0/12")}, ""},
		{"container of a user", []fact.Fact{box("arthur", bridge), route(inside, at("*", 443, "c1"), "10.8.0.0/24")}, ""},
		{"swarm", []fact.Fact{box("", bridge, fact.Network{Name: "ingress", IP: "10.0.0.5"}), route(inside, at("*", 443, "c1"), "10.8.0.0/24")}, ""},
		{"machine", []fact.Fact{route(caddy, at("0.0.0.0", 443, ""), "10.8.0.0/24", "127.0.0.1")}, "wg0"},
		{"other port, which something may feed", []fact.Fact{route(caddy, at("0.0.0.0", 8443, ""), "10.8.0.0/24", "127.0.0.1")}, ""},
		{"only from the machine", []fact.Fact{route(caddy, at("127.0.0.1", 443, ""), "10.8.0.0/24", "::1")}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			g := build(t, append(append([]fact.Fact{}, twoVPNs...), tt.facts...))
			if got := byID(g)["domain:a.example.com"].Attributes["limited_to"]; got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// Any user can write that their proxy has the site of someone else.
func TestProxyOfUser(t *testing.T) {
	bob := fact.ProcessRef(30)
	claim := fact.Route{By: bob, Hosts: []string{"bank.example.com"}, From: []string{"10.8.0.0/24"}, Listens: []fact.Endpoint{at("*", 8443, "")}}
	facts := append([]fact.Fact{fact.Process{PID: 30, PPID: 1, Name: "caddy", User: "bob"}, service(10, "nginx"), listen("0.0.0.0", 8443, "", 10), claim}, twoVPNs...)
	if a := byID(build(t, facts))["domain:bank.example.com"].Attributes; a["limited_to"] != "" || a["reach"] != "" {
		t.Errorf("believed: %v", a)
	}
	facts[2] = listen("0.0.0.0", 8443, "", 30)
	if a := byID(build(t, facts))["domain:bank.example.com"].Attributes; a["limited_to"] != "wg0" {
		t.Errorf("listens there, but got %v", a)
	}
}

func TestPatterns(t *testing.T) {
	route := func(host string, from []string) fact.Route {
		return fact.Route{By: caddy, Hosts: []string{host}, From: from, Listens: []fact.Endpoint{at("0.0.0.0", 443, "")}}
	}
	for pattern, open := range map[string]bool{"vault.*": true, "v*t.*.com": true, "shop.*": false} {
		g := build(t, append([]fact.Fact{route("vault.example.com", []string{"10.8.0.0/24"}), route(pattern, nil)}, twoVPNs...))
		if limited := byID(g)["domain:vault.example.com"].Attributes["limited_to"] != ""; limited == open {
			t.Errorf("%s: limited is %v", pattern, limited)
		}
	}
}

// Networks can be inside one another.
func TestClosestNetwork(t *testing.T) {
	g := []fact.Fact{
		fact.VPN{Tool: "openvpn", Interface: "tun0", Networks: []string{"10.0.0.0/8", "fe80::/64"}},
		fact.HostAddress{IP: "10.20.0.1", Interface: "eth1", Network: "10.20.0.0/24"},
		fact.HostAddress{IP: "fe80::1", Interface: "eth1", Network: "fe80::/64"},
	}
	for from, want := range map[string]string{
		"10.20.0.0/24": "10.20.0.0/24", "10.20.0.7": "10.20.0.7", "10.30.0.0/24": "tun0", "10.20.0.0/16": "10.20.0.0/16",
		"10.0.0.0/8": "10.0.0.0/8", "fe80::/64": "fe80::/64",
	} {
		facts := append([]fact.Fact{service(10, "app"), listen("0.0.0.0", 22, "", 10), listen("::", 22, "", 10)}, g...)
		rule := fact.FirewallRule{Action: "allow", From: from}
		got := build(t, append(facts, ufw(ipv4, "deny", rule), ufw(ipv6, "deny", rule)))
		if to := strings.Join(byID(got)["unit:app.service"].Listens[0].LimitedTo, ","); to != want {
			t.Errorf("%s: got %q, want %q", from, to, want)
		}
	}
}

func TestVPN(t *testing.T) {
	g := build(t, twoVPNs)
	n := byID(g)["vpn:wg0"]
	if n.Attributes["type"] != "wireguard" || n.Attributes["peers"] != "3" {
		t.Errorf("got %+v", n)
	}
	if len(g.Edges) != 1 || g.Edges[0].ID != "unit:wg-quick@wg0.service|provides|vpn:wg0" {
		t.Errorf("edges: %+v", g.Edges)
	}
}
