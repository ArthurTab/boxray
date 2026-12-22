package graph

import (
	"cmp"
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/fact"
)

// listener is a listening socket. namespace is the network namespace it is in:
// "" for the machine, else the Vantage of its facts.
type listener struct {
	namespace string
	host      string
	addr      netip.Addr // invalid for "*"
	port      uint16
	protocol  string
	pid       int
	bound     string // the only interface it is bound to, or ""
	plumbing  bool   // holds a published port on behalf of a container
}

// holders are programs that open ports on behalf of others: a unit that systemd
// starts on demand, or a container. They are never the target of a route.
var holders = []string{"systemd", "init", "docker-proxy", "dockerd", "conmon", "rootlessport", "rootlesskit", "pasta", "slirp4netns"}

// holds tells whether pid may hold a port for something else. A hidden process
// may.
func (x *index) holds(pid int) bool {
	p, ok := x.processes[pid]
	return !ok || slices.Contains(holders, p.Name)
}

type place struct {
	namespace string
	protocol  string
	port      uint16
}

type portChoice struct {
	port uint16
	tcp  bool
}

// index gives access to the facts by the identifiers that others refer to.
type index struct {
	containers    map[string]fact.Container // by ID
	processes     map[int]fact.Process      // ContainerID completed or cleared
	undescribed   map[string]bool           // container IDs without a fact.Container
	units         []fact.Unit
	unitCollector string
	listeners     []listener
	at            map[place][]listener // the same, by port
	inUse         map[place]bool       // with port 0: something listens there
	lowest        map[int]portChoice   // by PID
	onMachine     map[int]bool         // PIDs that listen outside containers
	connections   []sourced[fact.Connection]
	routes        []sourced[fact.Route]
	dependencies  []sourced[fact.Dependency]
	datastores    []fact.Datastore
	jobs          []fact.Job
	addresses     map[netip.Addr]bool   // of the machine
	interfaces    map[netip.Addr]string // that hold them
	firewalls     []fact.Firewall
	vpns          map[string]fact.VPN       // by interface
	networks      map[string][]netip.Prefix // by interface
	deployments   []fact.Deployment
	details       []sourced[fact.Detail]
	certificates  []fact.Certificate
	guests        []fact.Guest
	unixSockets   []fact.UnixSocket
	apps          map[int]fact.App  // by PID
	namespaces    map[string]string // container ID to the namespace it is in
	proxies       map[int]bool      // PIDs of docker-proxy, or of dockerd in its place
}

func newIndex(sources []Source) index {
	x := index{
		containers: map[string]fact.Container{}, processes: map[int]fact.Process{}, undescribed: map[string]bool{},
		addresses: map[netip.Addr]bool{}, interfaces: map[netip.Addr]string{}, vpns: map[string]fact.VPN{}, networks: map[string][]netip.Prefix{}, namespaces: map[string]string{}, proxies: map[int]bool{}, apps: map[int]fact.App{},
		at: map[place][]listener{}, inUse: map[place]bool{}, lowest: map[int]portChoice{}, onMachine: map[int]bool{},
	}
	// The order of facts must not matter, so they are put in one first.
	type entry struct {
		key string
		sourced[fact.Fact]
	}
	var all []entry
	for _, s := range sources {
		for _, f := range s.Facts {
			all = append(all, entry{fmt.Sprintf("%T%+v %s", f, f, s.Collector), sourced[fact.Fact]{f, s.Collector}})
		}
	}
	slices.SortFunc(all, func(a, b entry) int { return cmp.Compare(a.key, b.key) })

	var sockets []fact.Listener
	var containers []fact.Container
	for _, e := range all {
		switch f := e.fact.(type) {
		case fact.Container:
			containers = append(containers, f)
		case fact.Process:
			x.processes[f.PID] = f
		case fact.Unit:
			x.units = append(x.units, f)
			x.unitCollector = e.collector
		case fact.Listener:
			sockets = append(sockets, f)
		case fact.Connection:
			x.connections = append(x.connections, sourced[fact.Connection]{f, e.collector})
		case fact.Route:
			x.routes = append(x.routes, sourced[fact.Route]{f, e.collector})
		case fact.Dependency:
			x.dependencies = append(x.dependencies, sourced[fact.Dependency]{f, e.collector})
		case fact.Datastore:
			x.datastores = append(x.datastores, f)
		case fact.Job:
			x.jobs = append(x.jobs, f)
		case fact.HostAddress:
			if a, err := netip.ParseAddr(f.IP); err == nil {
				x.addresses[a.Unmap()] = true
				x.interfaces[a.Unmap()] = f.Interface
			}
			if n, err := netip.ParsePrefix(f.Network); err == nil {
				x.networks[f.Interface] = append(x.networks[f.Interface], n)
			}
		case fact.Firewall:
			x.firewalls = append(x.firewalls, f)
		case fact.VPN:
			x.vpns[f.Interface] = f
			for _, s := range f.Networks {
				if n, err := netip.ParsePrefix(s); err == nil {
					x.networks[f.Interface] = append(x.networks[f.Interface], n)
				}
			}
		case fact.Deployment:
			x.deployments = append(x.deployments, f)
		case fact.Detail:
			x.details = append(x.details, sourced[fact.Detail]{f, e.collector})
		case fact.Certificate:
			x.certificates = append(x.certificates, f)
		case fact.Guest:
			x.guests = append(x.guests, f)
		case fact.UnixSocket:
			x.unixSockets = append(x.unixSockets, f)
		case fact.App:
			x.apps[f.PID] = f
		}
	}
	mainPID := fact.MainPIDs(x.processes, containers)
	for _, c := range containers {
		if c.User != "" && mainPID[c.PID] != c.ID {
			c.PID = 0 // not believed
			c.Ports = nil
		}
		if c.User != "" {
			c.Ports = slices.DeleteFunc(slices.Clone(c.Ports), func(p fact.PortMapping) bool { return !x.opened(sockets, p, c.User) })
		}
		x.containers[c.ID] = c
	}
	x.assignContainers(mainPID)
	x.assignNamespaces(sockets)
	x.addListeners(sockets)
	return x
}

// opened tells whether a process of a user listens on a port that a container of
// that user claims to publish. The claim is in a file that the user can write.
func (x *index) opened(sockets []fact.Listener, p fact.PortMapping, user string) bool {
	return slices.ContainsFunc(sockets, func(s fact.Listener) bool {
		if s.Endpoint.Vantage != "" || s.Endpoint.Port != p.HostPort || s.Protocol != p.Protocol || x.processes[s.PID].User != user {
			return false
		}
		addr, _ := netip.ParseAddr(s.Endpoint.Host)
		claimed, _ := netip.ParseAddr(p.HostIP)
		return addr.Unmap() == claimed.Unmap() || isWildcard(addr) && isWildcard(claimed)
	})
}

// assignContainers completes the container of each process.
func (x *index) assignContainers(mainPID map[int]string) {
	fact.AssignContainers(x.processes, mainPID)
	for _, p := range x.processes {
		// Users can name their own cgroups like containers: believe only what a
		// runtime reported.
		if _, ok := x.containers[p.ContainerID]; !ok && p.ContainerID != "" {
			x.undescribed[p.ContainerID] = true
		}
	}
}

// assignNamespaces finds which containers share a network namespace: the facts
// name a namespace after one of them only, but the PIDs tell who is inside.
func (x *index) assignNamespaces(sockets []fact.Listener) {
	for id, c := range x.containers {
		x.namespaces[id] = id
		if c.HostNet {
			x.namespaces[id] = ""
		}
	}
	join := func(vantage string, pid int) {
		if p, ok := x.processes[pid]; ok && vantage != "" && p.ContainerID != "" && p.Unit == "" {
			x.namespaces[p.ContainerID] = vantage
			x.namespaces[vantage] = vantage
		}
	}
	for _, l := range sockets {
		join(l.Endpoint.Vantage, l.PID)
	}
	for _, c := range x.connections {
		join(c.fact.Local.Vantage, c.fact.PID)
	}
	// Containers without any socket, or whose processes are hidden.
	for id, c := range x.containers {
		if ns, ok := x.namespaces[c.NetOf]; ok && c.NetOf != "" {
			x.namespaces[id] = ns
		}
	}
}

func (x *index) namespace(vantage string) string {
	if ns, ok := x.namespaces[vantage]; ok {
		return ns
	}
	return vantage
}

func (x *index) addListeners(sockets []fact.Listener) {
	for _, s := range sockets {
		l := listener{
			namespace: x.namespace(s.Endpoint.Vantage), host: s.Endpoint.Host, port: s.Endpoint.Port,
			protocol: s.Protocol, pid: s.PID, bound: s.Interface,
		}
		if a, err := netip.ParseAddr(l.host); err == nil {
			l.addr = a.Unmap()
		}
		// The DNS server that Docker runs inside the namespace of containers.
		if l.namespace != "" && (l.addr == netip.AddrFrom4([4]byte{127, 0, 0, 11}) || x.processes[l.pid].Unit != "") {
			continue
		}
		if l.namespace == "" {
			for _, c := range x.containers {
				for _, p := range c.Ports {
					hostIP, _ := netip.ParseAddr(p.HostIP)
					same := hostIP.Unmap() == l.addr || isWildcard(hostIP) && isWildcard(l.addr)
					if p.HostPort == l.port && p.Protocol == l.protocol && same && x.holds(l.pid) {
						l.plumbing = true
						x.proxies[l.pid] = l.pid != 0
					}
				}
			}
		}
		x.listeners = append(x.listeners, l)
		at := place{l.namespace, l.protocol, l.port}
		x.at[at] = append(x.at[at], l)
		x.inUse[place{l.namespace, l.protocol, 0}] = true
		if l.namespace == "" {
			x.onMachine[l.pid] = true
		}
		best, found := x.lowest[l.pid]
		isTCP := l.protocol == "tcp"
		if !l.plumbing && (isTCP || l.port < firstEphemeral) && (!found || isTCP && !best.tcp || isTCP == best.tcp && l.port < best.port) {
			x.lowest[l.pid] = portChoice{l.port, isTCP}
		}
	}
}

func isWildcard(a netip.Addr) bool { return !a.IsValid() || a.IsUnspecified() }

// firstEphemeral is where Linux starts to pick temporary ports, by default. A UDP
// client looks like a listener on one of them.
const firstEphemeral = 32768

// lowestPort identifies a standalone process: PIDs do not survive a restart. TCP
// ports come first, as UDP ones are often temporary. Children of the same
// program share the identity of their parent.
func (x *index) lowestPort(p fact.Process) (uint16, bool) {
	for range len(x.processes) {
		if best, found := x.lowest[p.PID]; found {
			return best.port, true
		}
		parent, ok := x.processes[p.PPID]
		if !ok || parent.Name != p.Name {
			break
		}
		p = parent
	}
	return 0, false
}

// isServer tells whether something listens on the local end of a connection.
func (x *index) isServer(c fact.Connection) bool {
	return len(x.at[place{x.namespace(c.Local.Vantage), c.Protocol, c.Local.Port}]) > 0
}

// endpointOwner is what answers at an endpoint: a container, or a process.
type endpointOwner struct {
	container string
	pid       int
	silent    bool // its listeners are known, and none is on that port
}

func (b *builder) ownerNode(o endpointOwner) *Node {
	if o.container != "" {
		return b.ref(fact.Ref{Kind: fact.RefContainer, ID: o.container})
	}
	return b.owner(o.pid, true)
}

func (b *builder) names(owners []endpointOwner) []string {
	var names []string
	for _, o := range owners {
		names = append(names, b.ownerNode(o).Name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// localDomains are those that home networks add to the name of a machine.
var localDomains = []string{".local", ".lan", ".home"}

// resolution is the answer to "what is at this endpoint?". All its fields empty
// means that it should be on the machine, but nothing known is there.
type resolution struct {
	owners    []endpointOwner
	ambiguous bool // owners are candidates, not answers
	external  bool
}

func (b *builder) resolve(e fact.Endpoint, protocol string) resolution {
	key := lookup{e, protocol}
	r, ok := b.resolved[key]
	if !ok {
		r = b.find(e, protocol)
		b.resolved[key] = r
	}
	return r
}

type lookup struct {
	endpoint fact.Endpoint
	protocol string
}

func (b *builder) find(e fact.Endpoint, protocol string) resolution {
	ns := b.namespace(e.Vantage)
	host := strings.TrimSuffix(strings.ToLower(e.Host), ".")
	addr, err := netip.ParseAddr(host)
	addr = addr.Unmap().WithZone("")
	isIP := err == nil

	if host == "" || host == "localhost" || host == "*" || isIP && addr.IsUnspecified() {
		return b.at(ns, netip.Addr.IsLoopback, e.Port, protocol)
	}
	if isIP && addr.IsLoopback() {
		return b.at(ns, func(a netip.Addr) bool { return a == addr }, e.Port, protocol)
	}
	if host == "host.docker.internal" || host == "host.containers.internal" {
		return b.at("", func(a netip.Addr) bool { return !a.IsLoopback() }, e.Port, protocol)
	}

	if found := b.containersAt(ns, host, addr); len(found) > 0 {
		var owners []endpointOwner
		for _, c := range found {
			owners = append(owners, b.inside(c, e.Port, protocol))
		}
		// Several containers with one name are replicas, and Docker answers with
		// all of them. Several with one address are on unrelated networks.
		return b.unique(owners, !isIP)
	}
	if name, _, _ := strings.Cut(host, "."); b.hostname != "" && b.hostname != "localhost" && (host == b.hostname || name == b.hostname && slices.Contains(localDomains, host[len(name):])) {
		return b.at("", func(a netip.Addr) bool { return !a.IsLoopback() }, e.Port, protocol)
	}
	if isIP && b.addresses[addr] {
		return b.at("", func(a netip.Addr) bool { return a == addr }, e.Port, protocol)
	}
	if ns != "" && !isIP && !strings.Contains(host, ".") {
		// The name of a container that is stopped, or on networks that are not
		// known. It is not a site.
		return resolution{}
	}
	return resolution{external: true}
}

// containersAt finds containers by address, or by name from another container.
// Names, and addresses if possible, are looked up on the networks that the
// namespace ns is attached to.
//
// ponytail: only the IPv4 address of a container is known, so one reached over
// IPv6 looks external.
func (b *builder) containersAt(ns, host string, addr netip.Addr) []fact.Container {
	networks := map[string]bool{}
	for id, c := range b.containers {
		if ns != "" && b.namespaces[id] == ns {
			for _, n := range c.Networks {
				networks[n.Name] = true
			}
		}
	}
	var shared, elsewhere []fact.Container
	for _, id := range slices.Sorted(maps.Keys(b.containers)) {
		c := b.containers[id]
		if c.PID == 0 {
			continue // stopped: Docker resolves neither its name nor its address
		}
		for _, n := range c.Networks {
			ip, err := netip.ParseAddr(n.IP)
			switch {
			case addr.IsValid() && err == nil && ip == addr:
				if networks[n.Name] {
					shared = append(shared, c)
				} else {
					elsewhere = append(elsewhere, c)
				}
			case !addr.IsValid() && networks[n.Name] && answers(c, n, host):
				shared = append(shared, c)
			}
		}
	}
	if len(shared) > 0 {
		return shared
	}
	return elsewhere
}

// answers tells whether Docker resolves host to c on network n. Case does not
// matter, and "web.myapp_default" works like "web".
func answers(c fact.Container, n fact.Network, host string) bool {
	short := strings.TrimSuffix(host, "."+strings.ToLower(n.Name))
	return slices.ContainsFunc(append([]string{c.Name}, n.Aliases...), func(name string) bool {
		return strings.EqualFold(name, host) || strings.EqualFold(name, short)
	})
}

// at finds what listens on a port of a namespace. exact tells which addresses
// the endpoint means; listeners on all addresses come after those.
func (b *builder) at(ns string, exact func(netip.Addr) bool, port uint16, protocol string) resolution {
	// Published ports first: this is what replaces docker-proxy by the container.
	if ns == "" {
		var owners []endpointOwner
		for _, id := range slices.Sorted(maps.Keys(b.containers)) {
			for _, p := range b.containers[id].Ports {
				hostIP, _ := netip.ParseAddr(p.HostIP)
				if p.HostPort == port && p.Protocol == protocol && (isWildcard(hostIP) || exact(hostIP.Unmap())) {
					owners = append(owners, b.inside(b.containers[id], p.ContainerPort, protocol))
				}
			}
		}
		if len(owners) > 0 {
			return b.unique(owners, false)
		}
	}
	for _, match := range []func(netip.Addr) bool{
		func(a netip.Addr) bool { return !isWildcard(a) && exact(a) },
		isWildcard,
	} {
		var owners []endpointOwner
		for _, l := range b.index.at[place{ns, protocol, port}] {
			if l.plumbing || b.holds(l.pid) || !match(l.addr) {
				continue
			}
			id := b.processes[l.pid].ContainerID
			if _, described := b.containers[id]; described {
				owners = append(owners, endpointOwner{container: id})
			} else {
				owners = append(owners, endpointOwner{pid: l.pid})
			}
		}
		if len(owners) > 0 {
			return b.unique(owners, false)
		}
	}
	return resolution{}
}

// inside finds which container answers on a port of c: another one may share its
// network, as behind a VPN container. It is c itself when nothing says otherwise.
func (b *builder) inside(c fact.Container, port uint16, protocol string) endpointOwner {
	other := ""
	ns := b.namespaces[c.ID]
	if ns == "" {
		return endpointOwner{container: c.ID}
	}
	listeners := b.index.at[place{ns, protocol, port}]
	for _, l := range listeners {
		id := b.processes[l.pid].ContainerID
		if _, described := b.containers[id]; !described {
			continue
		}
		if id == c.ID {
			return endpointOwner{container: c.ID}
		}
		if other == "" {
			other = id
		}
	}
	if other != "" {
		return endpointOwner{container: other}
	}
	return endpointOwner{container: c.ID, silent: b.inUse[place{ns, protocol, 0}] && len(listeners) == 0}
}

// unique merges owners that are the same node.
func (b *builder) unique(owners []endpointOwner, severalAllowed bool) resolution {
	seen := map[*Node]bool{}
	known := map[endpointOwner]bool{} // finding a node takes longer
	owners = slices.DeleteFunc(owners, func(o endpointOwner) bool {
		if known[o] {
			return true
		}
		known[o] = true
		n := b.ownerNode(o)
		if seen[n] {
			return true
		}
		seen[n] = true
		return false
	})
	return resolution{owners: owners, ambiguous: len(owners) > 1 && !severalAllowed}
}
