package graph

import (
	"maps"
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
	if out.Reach == reachVPN && out.Firewall != blocked {
		out.LimitedTo = []string{out.Interface}
	} else if out.Firewall == limited {
		out.LimitedTo = b.accepted(l)
	}
	out.Unsure = out.Firewall == "" && len(b.filters) > 0
	return out
}

// opensItself tells whether the program behind a socket adds rules for it before
// those of the firewall: Docker for the ports of Swarm services, or of containers
// that nothing described, and Tailscale for its own port.
func (b *builder) opensItself(l listener) bool {
	switch b.processes[l.pid].Name {
	case "dockerd":
		// Its own ports are like any other: its API, and those of Swarm.
		return !slices.Contains([]uint16{2375, 2376, 2377, 7946}, l.port)
	case "docker-proxy":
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
	out := Listen{Address: p.HostIP, Port: p.HostPort, Protocol: p.Protocol, Inside: p.ContainerPort}
	addr, _ := netip.ParseAddr(p.HostIP)
	addr = addr.Unmap()
	out.Interface, out.Reach = b.reach(addr, "")
	filters := b.filters[ipv4]
	// Without root, a program receives them on the machine like any other.
	if c.User == "" && out.Reach != reachLoopback && addr.Is4() && len(filters) == 1 && slices.Contains(filters[0].Bypass, c.Runtime) {
		out.Firewall = bypassed
	}
	if out.Reach == reachVPN {
		out.LimitedTo = []string{out.Interface}
	}
	out.Unsure = out.Firewall == "" && len(b.filters) > 0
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

// audience is who gets to a site.
type audience struct {
	rank    int  // in reaches, by its addresses alone
	limited bool // to those in to: false also when it is not known
	to      []string
	by      []string // what limits it: "address", "firewall" or "proxy"
}

// maxSources limits what is listed. Beyond, it is more likely the network of a CDN,
// which leads anyone there, than a few machines.
const maxSources = 16

// or adds another way in.
func (a audience) or(other audience) audience {
	if other.rank == unknownReach || a.rank != unknownReach && other.rank > a.rank {
		a.rank = other.rank
	}
	a.to, a.by = union(a.to, other.to), union(a.by, other.by)
	if a.limited = a.limited && other.limited && len(a.to) <= maxSources; !a.limited {
		a.to, a.by = nil, nil
	}
	return a
}

func union(a, b []string) []string {
	all := slices.Concat(a, b)
	slices.Sort(all)
	return slices.Compact(all)
}

// addReach tells who can get to each domain, by all the ways that its proxies serve
// it. Nothing is said when it is not sure.
func (b *builder) addReach() {
	merge := func(all map[string]audience, key string, a audience) {
		if old, ok := all[key]; ok {
			a = old.or(a)
		}
		all[key] = a
	}
	known := map[fact.Endpoint]audience{} // finding out can take long
	found := map[string]audience{}        // by name, as the proxies write it
	empty := map[string]audience{}        // the same, where no one gets anything
	anyHost := map[string]audience{}      // by target, for routes that accept any name
	leads := map[string]map[string]bool{} // domains by target
	servers := map[string]string{}        // the first collector that found each domain
	for _, r := range b.routes {
		proxy := b.ref(r.fact.By)
		if proxy == nil {
			continue
		}
		who := audience{rank: unknownReach}
		if r.fact.Through == "" && !b.behind[proxy.ID] && b.serves(r.fact, proxy) {
			for i, e := range r.fact.Listens {
				one, ok := known[e]
				if !ok {
					one = b.servedTo(e)
					known[e] = one
				}
				if i == 0 {
					who = one
				} else {
					who = who.or(one)
				}
			}
			if to, ok := b.sources(r.fact.From); ok && !who.limited && b.seesVisitors(r.fact) {
				who.limited, who.to, who.by = true, to, []string{"proxy"}
			}
		}
		into := found
		if r.fact.From != nil && len(r.fact.From) == 0 {
			into = empty
		}
		for _, h := range r.fact.Hosts {
			merge(into, h, who)
			if old, ok := servers[h]; !ok || r.collector < old {
				servers[h] = r.collector
			}
		}
		for _, target := range b.targets(r.fact) {
			if len(r.fact.Hosts) == 0 {
				merge(anyHost, target, who)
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
	for target, who := range anyHost {
		for h := range leads[target] {
			merge(found, h, who)
		}
	}

	var patterns []string
	for h := range found {
		if strings.Contains(strings.TrimPrefix(h, "*."), "*") {
			patterns = append(patterns, h)
		}
	}
	if len(patterns) > maxPatterns {
		return
	}
	hidden := b.hasHiddenTunnel()
	for _, n := range b.nodes {
		if n.Kind != "domain" {
			continue
		}
		who, ok := found[n.Name]
		if !ok {
			if who, ok = empty[n.Name]; !ok {
				continue
			}
		}
		// A wildcard answers to the name too, maybe elsewhere.
		for rest, more := n.Name, true; more; {
			if _, rest, more = strings.Cut(rest, "."); more {
				if other, ok := found["*."+rest]; ok {
					who = who.or(other)
				}
			}
		}
		for _, p := range patterns {
			// What is between the stars is ignored: that can only find more.
			first, last := strings.Index(p, "*"), strings.LastIndex(p, "*")
			if strings.HasPrefix(n.Name, p[:first]) && strings.HasSuffix(n.Name, p[last+1:]) {
				who = who.or(found[p])
			}
		}
		if who.rank != unknownReach && (reaches[who.rank] != reachVPN || !hidden) {
			n.set("reach", reaches[who.rank])
		}
		if who.limited && len(who.to) > 0 && !hidden {
			n.set("limited_to", strings.Join(who.to, ","))
			n.set("limited_by", strings.Join(who.by, ","))
			b.giveAccess(who.to, n, Evidence{servers[n.Name], "limited by " + strings.Join(who.by, ", ")})
		}
	}
}

// addVPNs makes a node of each private network, with what is only open to it.
func (b *builder) addVPNs() {
	for name, v := range b.vpns {
		n := b.node("vpn", name, name)
		n.set("type", v.Tool)
		if v.Peers != "" {
			n.set("peers", v.Peers)
		}
		if by := b.ref(v.By); by != nil {
			b.edge(by, provides, n, declared, Evidence{v.Tool, "interface " + name})
		}
	}
	type port struct {
		number   uint16
		protocol string
	}
	for _, n := range slices.Collect(maps.Values(b.nodes)) {
		open := map[port]bool{} // to others
		for _, l := range n.Listens {
			if l.Reach != reachLoopback && l.Firewall != blocked && len(l.LimitedTo) == 0 {
				open[port{l.Port, l.Protocol}] = true
			}
		}
		for _, l := range n.Listens {
			if len(l.LimitedTo) > 0 && !open[port{l.Port, l.Protocol}] {
				evidence := Evidence{"socket", address(fact.Endpoint{Host: l.Address, Port: l.Port})}
				if l.Reach != reachVPN {
					evidence = Evidence{b.filters[ipv4or6(l.Address)][0].Tool, "port " + strconv.Itoa(int(l.Port))}
				}
				b.giveAccess(l.LimitedTo, n, evidence)
			}
		}
	}
}

func ipv4or6(host string) string {
	if a, err := netip.ParseAddr(host); err == nil && a.Is6() && !a.Is4In6() {
		return ipv6
	}
	return ipv4
}

// giveAccess links the VPNs among those that can reach a node to it.
func (b *builder) giveAccess(to []string, n *Node, evidence Evidence) {
	for _, name := range to {
		if _, ok := b.vpns[name]; ok {
			b.edge(b.node("vpn", name, name), givesAccess, n, declared, evidence)
		}
	}
}

// serves tells whether a proxy can be believed about where it serves a route. Any user
// can run one, and write in its configuration that it has the sites of others: it must
// then listen there.
func (b *builder) serves(r fact.Route, proxy *Node) bool {
	switch r.By.Kind {
	case fact.RefUnit:
		return true
	case fact.RefContainer:
		// Ports that the container of a user claims to publish are checked elsewhere.
		if b.containers[r.By.ID].User == "" || b.namespace(r.By.ID) != "" {
			return true
		}
	}
	return len(r.Listens) > 0 && !slices.ContainsFunc(r.Listens, func(e fact.Endpoint) bool {
		addr, _ := netip.ParseAddr(e.Host)
		return !slices.ContainsFunc(b.index.at[place{"", "tcp", e.Port}], func(l listener) bool {
			return (l.addr == addr.Unmap() || isWildcard(l.addr)) && l.pid != 0 && b.owner(l.pid, true) == proxy
		})
	})
}

// seesVisitors tells whether a proxy that sorts visitors by address sees theirs, and
// not that of a program in front of it, which would then be let in with everyone.
func (b *builder) seesVisitors(r fact.Route) bool {
	overlaps := func(network netip.Prefix) bool {
		return slices.ContainsFunc(r.From, func(s string) bool {
			if a, err := netip.ParseAddr(s); err == nil {
				return network.Contains(a)
			}
			p, err := netip.ParsePrefix(s)
			return err != nil || network.Overlaps(p)
		})
	}
	loopback := overlaps(netip.MustParsePrefix("127.0.0.0/8")) || overlaps(netip.MustParsePrefix("::1/128"))
	if r.By.Kind != fact.RefContainer || b.namespace(r.By.ID) == "" {
		// Such as sslh, which gives the visitors of port 443 to another port.
		return !loopback || len(r.Listens) > 0 && !slices.ContainsFunc(r.Listens, func(e fact.Endpoint) bool {
			a, err := netip.ParseAddr(e.Host)
			return err == nil && a.IsLoopback() || e.Port != 80 && e.Port != 443
		})
	}
	// The runtime can bring visitors with its own address, which is in one of the
	// networks of the container. Without root it always may, with others.
	if loopback {
		return false
	}
	for id, c := range b.containers {
		if b.namespaces[id] != b.namespace(r.By.ID) {
			continue
		}
		for _, n := range c.Networks {
			a, err := netip.ParseAddr(n.IP)
			if err != nil {
				continue
			}
			bits := 16 // the size of the network is not known, and rarely larger
			if a.Is6() {
				bits = 64
			}
			if network, err := a.Prefix(bits); err != nil || n.Name == "ingress" || overlaps(network) {
				return false
			}
		}
		if c.User != "" {
			return false
		}
	}
	return true
}

// sources names those that a list of IPs and CIDRs lets in: by the interface for the
// addresses of a VPN. ok is false when it says nothing, or lets in too many.
func (b *builder) sources(from []string) (names []string, ok bool) {
	if from == nil || len(from) > maxSources {
		return nil, false
	}
	for _, s := range from {
		some, ok := b.source(s)
		if !ok {
			return nil, false
		}
		names = append(names, some...)
	}
	return union(names, nil), true
}

// source is sources for one of them. The machine itself is not named.
func (b *builder) source(s string) (names []string, ok bool) {
	p, err := netip.ParsePrefix(s)
	if err != nil {
		a, err := netip.ParseAddr(s)
		if err != nil {
			return nil, false
		}
		p = netip.PrefixFrom(a.WithZone(""), a.BitLen())
	}
	p = p.Masked()
	switch {
	case p.Addr().IsLoopback() && p.Bits() >= 8:
		return nil, true
	case p.Bits() < 8 && p.String() != "fc00::/7": // a good part of the Internet
		return nil, false
	}
	// The closest network around it, which the machine uses to answer.
	closest, bits, inside := []string{}, -1, false
	for _, iface := range slices.Sorted(maps.Keys(b.networks)) {
		for _, n := range b.networks[iface] {
			_, vpn := b.vpns[iface]
			switch {
			case n.Addr().IsLinkLocalUnicast(): // the same on all interfaces
			case n.Bits() <= p.Bits() && n.Contains(p.Addr()):
				if n.Bits() > bits {
					closest, bits = nil, n.Bits()
				}
				if n.Bits() == bits && !slices.Contains(closest, iface) {
					closest = append(closest, iface)
				}
			case p.Contains(n.Addr()):
				// Such as all private addresses: the VPN is one of the ways in.
				if inside = true; vpn && !slices.Contains(names, iface) {
					names = append(names, iface)
				}
			}
		}
	}
	if len(closest) == 1 && !inside {
		if _, vpn := b.vpns[closest[0]]; vpn {
			return closest, true
		}
	}
	if p.IsSingleIP() {
		return append(names, p.Addr().String()), true
	}
	return append(names, p.String()), true
}

// accepted returns the only ones that the firewall lets reach a socket, or nil when
// it cannot be said shortly. Rules that refuse are ignored: the list can be too long,
// never too short.
func (b *builder) accepted(l listener) (names []string) {
	for family, filters := range b.filters {
		if l.addr.Is4() && family != ipv4 || l.addr.IsValid() && !l.addr.IsUnspecified() && !l.addr.Is4() && family != ipv6 {
			continue
		}
		certain := false
		for _, r := range filters[0].Rules {
			applies, always := matches(r, l)
			certain = applies && always
			if applies && (r.Action == "allow" || r.Action == "limit") {
				some, ok := b.ruleSource(r)
				if !ok {
					return nil
				}
				names = append(names, some...)
			}
			if certain {
				break
			}
		}
		if !certain && filters[0].Incoming == "allow" {
			return nil
		}
	}
	for name, v := range b.vpns {
		if v.Exempt && l.bound == "" {
			names = append(names, name)
		}
	}
	if names = union(names, nil); len(names) > maxSources {
		return nil
	}
	return names
}

// ruleSource names those that a rule accepts. An interface that is not that of a VPN
// can be the one of the Internet.
func (b *builder) ruleSource(r fact.FirewallRule) (names []string, ok bool) {
	if _, vpn := b.vpns[r.Interface]; vpn {
		return []string{r.Interface}, true
	}
	if r.Interface == "lo" {
		return nil, true
	}
	if r.From != "" {
		return b.source(r.From)
	}
	if to, err := netip.ParseAddr(r.To); err == nil {
		if iface, reach := b.reach(to.Unmap(), ""); reach == reachVPN {
			return []string{iface}, true
		}
	}
	return nil, false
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

// servedTo tells who can reach an address where a proxy listens. From a container,
// that is where its port is published.
func (b *builder) servedTo(e fact.Endpoint) audience {
	addr, _ := netip.ParseAddr(e.Host) // invalid for "*"
	addr = addr.Unmap()
	ns := b.namespace(e.Vantage)
	var ways []Listen
	if ns == "" {
		ways = append(ways, b.listen(listener{host: e.Host, addr: addr, port: e.Port, protocol: "tcp"}))
		// HTTP/3, for which the firewall can have other rules.
		for _, l := range b.index.at[place{"", "udp", e.Port}] {
			if l.addr == addr || isWildcard(l.addr) || isWildcard(addr) {
				ways = append(ways, b.listen(l))
			}
		}
	} else if isWildcard(addr) {
		for id, c := range b.containers {
			if b.namespaces[id] != ns {
				continue
			}
			for _, p := range c.Ports {
				if p.ContainerPort == e.Port {
					ways = append(ways, b.published(p, c))
				}
			}
		}
	}
	who := audience{rank: unknownReach}
	for i, l := range ways {
		one := audience{rank: slices.Index(reaches, l.Reach), limited: l.Firewall == blocked || len(l.LimitedTo) > 0, to: l.LimitedTo}
		if len(l.LimitedTo) > 0 {
			one.by = []string{"address"}
			if l.Reach != reachVPN {
				one.by = []string{"firewall"}
			}
		}
		if i == 0 {
			who = one
		} else {
			who = who.or(one)
		}
	}
	return who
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
