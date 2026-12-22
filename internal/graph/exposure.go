package graph

import (
	"net/netip"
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
	switch {
	case addr.IsLoopback() || bound == "lo":
		return iface, reachLoopback
	case vpn:
		return iface, reachVPN
	case isWildcard(addr) && bound != "":
		return iface, reachInterface
	case isWildcard(addr):
		return iface, reachAny
	case addr.IsPrivate() || addr.IsLinkLocalUnicast() || addr.IsMulticast() || tailnet.Contains(addr):
		return iface, reachPrivate
	}
	return iface, reachPublic
}

// reaches sorts the values of reach from the fewest people to the most.
var reaches = []string{reachLoopback, reachVPN, reachPrivate, reachInterface, reachPublic, reachAny}

// addReach tells who can reach the addresses where a proxy serves each domain: the
// widest of all. Nothing is said when any of them is not known, nor for a proxy that
// something else on the machine leads to, nor for loopback, which means the same.
func (b *builder) addReach() {
	const unknown = -1
	behind := map[string]bool{}
	for _, e := range b.edges {
		if e.Kind == routesTo {
			behind[e.To] = true
		}
	}
	known := map[fact.Endpoint]int{} // finding out can take long
	widest := map[string]int{}       // by domain
	merge := func(host string, rank int) {
		if old, ok := widest[host]; ok && (old == unknown || rank != unknown && rank < old) {
			return
		}
		widest[host] = rank
	}
	for _, r := range b.routes {
		if len(r.fact.Hosts) == 0 {
			continue
		}
		proxy := b.ref(r.fact.By)
		if proxy == nil {
			continue
		}
		rank := unknown
		if r.fact.Through == "" && !behind[proxy.ID] {
			for _, e := range r.fact.Listens {
				one, ok := known[e]
				if !ok {
					one = slices.Index(reaches, b.servedTo(e)) // -1 when it is not known
					known[e] = one
				}
				if rank = max(rank, one); one == unknown {
					rank = unknown
					break
				}
			}
		}
		for _, h := range r.fact.Hosts {
			merge(h, rank)
		}
	}
	for _, n := range b.nodes {
		if n.Kind != "domain" {
			continue
		}
		// A wildcard answers to the name too, maybe elsewhere.
		for rest := n.Name; ; {
			_, parent, ok := strings.Cut(rest, ".")
			if !ok {
				break
			}
			if rank, ok := widest["*."+parent]; ok && "*."+parent != n.Name {
				merge(n.Name, rank)
			}
			rest = parent
		}
		if rank := widest[n.Name]; rank > 0 {
			n.set("reach", reaches[rank])
		}
	}
}

// servedTo tells who can reach an address where a proxy listens, or "". From a
// container, that is where its port is published.
func (b *builder) servedTo(e fact.Endpoint) string {
	addr, _ := netip.ParseAddr(e.Host) // invalid for "*"
	addr = addr.Unmap()
	ns := b.namespace(e.Vantage)
	if ns == "" {
		_, reach := b.reach(addr, "")
		return reach
	}
	if !isWildcard(addr) {
		return ""
	}
	widest := -1
	for id, c := range b.containers {
		if b.namespaces[id] != ns {
			continue
		}
		for _, p := range c.Ports {
			if p.ContainerPort == e.Port && p.Protocol == "tcp" {
				ip, _ := netip.ParseAddr(p.HostIP)
				_, reach := b.reach(ip.Unmap(), "")
				widest = max(widest, slices.Index(reaches, reach))
			}
		}
	}
	if widest < 0 {
		return ""
	}
	return reaches[widest]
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
