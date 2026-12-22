package graph

import (
	"net/netip"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/fact"
)

// Who can reach a port, by where it listens. "any" is any address of the machine:
// a router or the firewall of a hosting provider can still be in between.
const (
	reachLoopback  = "loopback"
	reachVPN       = "vpn"
	reachInterface = "interface"
	reachPrivate   = "private"
	reachPublic    = "public"
	reachAny       = "any"
)

// What the firewall of the machine does with a port. Nothing is said when it is
// not sure: "blocked" by mistake is worse than no answer.
const (
	allowed  = "allowed"
	blocked  = "blocked"
	limited  = "limited"  // to some sources, interfaces or addresses
	bypassed = "bypassed" // a container runtime lets it in before the rules
)

const ipv4, ipv6 = "ipv4", "ipv6"

// checkFirewalls keeps the active firewalls by family.
func (b *builder) checkFirewalls() {
	for _, f := range b.firewalls {
		if f.Active {
			b.filters[f.Family] = append(b.filters[f.Family], f)
		}
	}
	for _, family := range []string{ipv4, ipv6} {
		if len(b.filters[family]) > 1 {
			b.warn("unresolved_value", "several firewalls are active for "+family+", so what they do together with each port is not known")
		}
	}
}

func (b *builder) reportFirewalls() (all []Firewall) {
	for _, f := range b.firewalls {
		out := Firewall{
			Tool: f.Tool, Family: f.Family, Active: f.Active, Incoming: f.Incoming,
			Incomplete: f.Incomplete, BypassedBy: slices.Sorted(slices.Values(f.Bypass)),
		}
		for _, r := range f.Rules {
			out.Rules = append(out.Rules, FirewallRule(r))
		}
		all = append(all, out)
	}
	return all
}

// listen describes a socket of the machine itself.
func (b *builder) listen(l listener) Listen {
	out := Listen{Address: l.host, Port: l.port, Protocol: l.protocol}
	out.Interface, out.Reach = b.reach(l.addr, l.bound)
	if out.Reach != reachLoopback && !b.vpns[out.Interface].Exempt && !b.opensItself(l) {
		out.Firewall = b.verdict(l)
	}
	return out
}

// opensItself tells whether the program behind a socket adds rules for it before
// those of the firewall: Docker for the ports of Swarm services, or of containers
// that nothing described, and Tailscale for its own port.
func (b *builder) opensItself(l listener) bool {
	switch b.processes[l.pid].Name {
	case "dockerd", "docker-proxy":
		return true
	case "tailscaled":
		return l.protocol == "udp"
	}
	return false
}

// published describes a port that a container runtime forwards to a container.
// The runtime redirects it before the rules for incoming traffic, unless a proxy
// receives it on the machine, as for IPv6 to a container without an IPv6 address.
// Only IPv4 is therefore certain.
func (b *builder) published(p fact.PortMapping, c fact.Container) Listen {
	out := Listen{Address: p.HostIP, Port: p.HostPort, Protocol: p.Protocol}
	addr, _ := netip.ParseAddr(p.HostIP)
	addr = addr.Unmap()
	out.Interface, out.Reach = b.reach(addr, "")
	filters := b.filters[ipv4]
	// Without root, a program receives them on the machine like any other.
	if c.User == "" && out.Reach != reachLoopback && addr.Is4() && len(filters) == 1 && slices.Contains(filters[0].Bypass, c.Runtime) {
		out.Firewall = bypassed
	}
	return out
}

// tailnet is the range that carriers and Tailscale use, which is not routed on
// the Internet.
var tailnet = netip.MustParsePrefix("100.64.0.0/10")

// reach tells who can reach an address, and by which interface if there is only
// one. addr is invalid for "*".
func (b *builder) reach(addr netip.Addr, bound string) (iface, reach string) {
	iface = bound
	if iface == "" {
		iface = b.interfaces[addr.WithZone("")]
	}
	_, vpn := b.vpns[iface]
	private := addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || tailnet.Contains(addr)
	switch {
	case addr.IsLoopback() || bound == "lo":
		return iface, reachLoopback
	case vpn && (private || isWildcard(addr)): // a VPN can also bring a public address
		return iface, reachVPN
	case isWildcard(addr) && bound != "":
		return iface, reachInterface
	case isWildcard(addr):
		return iface, reachAny
	case private:
		return iface, reachPrivate
	}
	return iface, reachPublic
}

// reaches are those that say something sure about a site, from the fewest people to
// the most. Loopback means that visitors come through something else, and a router
// or a hosting provider often leads a public address to a private one.
var reaches = []string{reachVPN, reachPublic, reachAny}

const unknownReach = -1

// tunnels bring visitors from the Internet to any address of the machine.
var tunnels = []string{"cloudflared", "newt", "ngrok", "frpc"}

// maxPatterns limits the names with a star elsewhere than in front, such as "vault.*".
const maxPatterns = 100

// addReach tells who can reach the addresses where a proxy serves each domain: the
// widest of all. Nothing is said when it is not sure.
func (b *builder) addReach() {
	merge := func(all map[string]int, key string, rank int) {
		if old, ok := all[key]; !ok || rank == unknownReach || old != unknownReach && rank > old {
			all[key] = rank
		}
	}
	known := map[fact.Endpoint]int{}      // finding out can take long
	widest := map[string]int{}            // by name, as the proxies write it
	anyHost := map[string]int{}           // by target, for routes that accept any name
	leads := map[string]map[string]bool{} // domains by target
	for _, r := range b.routes {
		proxy := b.ref(r.fact.By)
		if proxy == nil {
			continue
		}
		rank := unknownReach
		if r.fact.Through == "" && !b.behind[proxy.ID] {
			for i, e := range r.fact.Listens {
				one, ok := known[e]
				if !ok {
					one = b.servedTo(e)
					known[e] = one
				}
				if one == unknownReach {
					rank = unknownReach
					break
				}
				if i == 0 || one > rank {
					rank = one
				}
			}
		}
		for _, h := range r.fact.Hosts {
			merge(widest, h, rank)
		}
		for _, target := range b.targets(r.fact) {
			if len(r.fact.Hosts) == 0 {
				merge(anyHost, target, rank)
				continue
			}
			if leads[target] == nil {
				leads[target] = map[string]bool{}
			}
			for _, h := range r.fact.Hosts {
				leads[target][h] = true
			}
		}
	}
	// The same program answers whatever the name.
	for target, rank := range anyHost {
		for h := range leads[target] {
			merge(widest, h, rank)
		}
	}

	var patterns []string
	for h := range widest {
		if strings.Contains(strings.TrimPrefix(h, "*."), "*") {
			patterns = append(patterns, h)
		}
	}
	hidden := b.hasHiddenTunnel()
	for _, n := range b.nodes {
		if n.Kind != "domain" {
			continue
		}
		rank, ok := widest[n.Name]
		if !ok || len(patterns) > maxPatterns {
			continue
		}
		own := map[string]int{"": rank}
		// A wildcard answers to the name too, maybe elsewhere.
		for rest, more := n.Name, true; more; {
			if _, rest, more = strings.Cut(rest, "."); more {
				if rank, ok := widest["*."+rest]; ok {
					merge(own, "", rank)
				}
			}
		}
		for _, p := range patterns {
			if ok, err := path.Match(p, n.Name); ok || err != nil {
				merge(own, "", widest[p])
			}
		}
		if rank = own[""]; rank != unknownReach && (reaches[rank] != reachVPN || !hidden) {
			n.set("reach", reaches[rank])
		}
	}
}

// targets returns what a route leads to: nodes, or addresses without a known owner.
func (b *builder) targets(r fact.Route) (all []string) {
	for _, u := range r.Upstreams {
		if u.Socket != "" {
			all = append(all, u.Vantage+" "+u.Socket)
			continue
		}
		owners := b.resolve(u, "tcp").owners
		for _, o := range owners {
			all = append(all, b.ownerNode(o).ID)
		}
		if len(owners) == 0 {
			all = append(all, address(u))
		}
	}
	return all
}

// hasHiddenTunnel tells whether a tunnel runs of which no route is known.
func (b *builder) hasHiddenTunnel() bool {
	seen := map[*Node]bool{}
	for _, r := range b.routes {
		if r.fact.Through != "" {
			seen[b.ref(r.fact.By)] = true
		}
	}
	for pid, p := range b.processes {
		if !slices.Contains(tunnels, p.Name) {
			continue
		}
		if n := b.owner(pid, false); n == nil || !seen[n] {
			return true
		}
	}
	return false
}

// servedTo tells who can reach an address where a proxy listens, as a rank of
// reaches. From a container, that is where its port is published.
func (b *builder) servedTo(e fact.Endpoint) int {
	addr, _ := netip.ParseAddr(e.Host) // invalid for "*"
	addr = addr.Unmap()
	ns := b.namespace(e.Vantage)
	if ns == "" {
		_, reach := b.reach(addr, "")
		return slices.Index(reaches, reach)
	}
	widest := unknownReach
	if !isWildcard(addr) {
		return widest
	}
	for id, c := range b.containers {
		if b.namespaces[id] != ns {
			continue
		}
		for _, p := range c.Ports {
			if p.ContainerPort != e.Port || p.Protocol != "tcp" {
				continue
			}
			ip, _ := netip.ParseAddr(p.HostIP)
			_, reach := b.reach(ip.Unmap(), "")
			rank := slices.Index(reaches, reach)
			if rank == unknownReach {
				return rank
			}
			widest = max(widest, rank)
		}
	}
	return widest
}

// verdict tells what the firewall does with a socket, or "" when it is not known.
func (b *builder) verdict(l listener) string {
	families := []string{ipv4, ipv6}
	if l.addr.Is4() {
		families = families[:1]
	} else if l.addr.IsValid() && !l.addr.IsUnspecified() {
		families = families[1:]
	}
	result := ""
	for i, family := range families {
		filters := b.filters[family]
		if len(filters) != 1 || filters[0].Incomplete || filters[0].Incoming == "" {
			return ""
		}
		one := judge(filters[0], l)
		switch {
		case i == 0 || one == result:
			result = one
		case l.addr.IsValid():
			// "::" may be for IPv6 only, or for both.
			return ""
		default:
			result = limited
		}
	}
	if result == blocked && l.bound == "" {
		for _, v := range b.vpns {
			if v.Exempt && isWildcard(l.addr) {
				return limited
			}
			if v.Exempt {
				return "" // the VPN may lead to the other addresses of the machine too
			}
		}
	}
	return result
}

// judge follows the rules of one firewall, as it would for a packet of which only
// the destination is known. A rule that depends on anything else may decide or
// not: both what it does and what follows are then possible.
func judge(f fact.Firewall, l listener) string {
	accepts, refuses := false, false
	decide := func(action string) {
		if action == "allow" || action == "limit" {
			accepts = true
		} else {
			refuses = true
		}
	}
	certain := false
	for _, r := range f.Rules {
		applies, always := matches(r, l)
		if applies {
			decide(r.Action)
		}
		if certain = applies && always; certain {
			break
		}
	}
	if !certain {
		decide(f.Incoming)
	}
	switch {
	case accepts && refuses:
		return limited
	case accepts:
		return allowed
	}
	return blocked
}

// matches tells whether a rule can apply to what arrives at a socket, and whether
// it always does.
func matches(r fact.FirewallRule, l listener) (applies, always bool) {
	if r.Protocol != "" && r.Protocol != l.protocol || !hasPort(r.Ports, l.port) {
		return false, false
	}
	always = r.From == "" && r.SourcePorts == ""
	if r.To != "" {
		if isWildcard(l.addr) {
			always = false
		} else if !contains(r.To, l.addr) {
			return false, false
		}
	}
	if r.Interface != "" && !sameInterface(r.Interface, l.bound) {
		if l.bound != "" {
			return false, false
		}
		always = false
	}
	return true, always
}

// sameInterface compares names as iptables does: "eth+" is any that starts so.
func sameInterface(pattern, name string) bool {
	if prefix, ok := strings.CutSuffix(pattern, "+"); ok {
		return name != "" && strings.HasPrefix(name, prefix)
	}
	return pattern == name
}

// hasPort reads "80,443" and "6000:6007". An empty list is any port.
func hasPort(list string, port uint16) bool {
	if list == "" {
		return true
	}
	for item := range strings.SplitSeq(list, ",") {
		from, to, isRange := strings.Cut(item, ":")
		if !isRange {
			to = from
		}
		low, err := strconv.ParseUint(from, 10, 16)
		high, err2 := strconv.ParseUint(to, 10, 16)
		if err == nil && err2 == nil && uint64(port) >= low && uint64(port) <= high {
			return true
		}
	}
	return false
}

func contains(network string, addr netip.Addr) bool {
	if p, err := netip.ParsePrefix(network); err == nil {
		return p.Contains(addr.WithZone(""))
	}
	a, err := netip.ParseAddr(network)
	return err == nil && a == addr.WithZone("")
}
