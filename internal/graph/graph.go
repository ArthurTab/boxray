// Package graph links the facts of all collectors into nodes and edges. It is a
// pure function of the facts: see .agents/docs/correlation.md.
package graph

import (
	"cmp"
	"fmt"
	"maps"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/fact"
)

// Source is what one collector found.
type Source struct {
	Collector string
	Facts     []fact.Fact
}

type Graph struct {
	Nodes       []Node
	Edges       []Edge
	Firewalls   []Firewall
	Diagnostics []Diagnostic
	Pruned      int

	prune func(needed []string) Graph
}

// The JSON tags are those of the output format, a public API: see
// .agents/docs/json-output.md before changing these types.

type Node struct {
	ID         string            `json:"id"`
	Kind       string            `json:"kind"`
	Name       string            `json:"name"`
	Parent     string            `json:"parent,omitempty"`
	State      string            `json:"state,omitempty"`
	Listens    []Listen          `json:"listens,omitempty"`
	Attributes map[string]string `json:"attributes,omitempty"`
	// Programs are the names of what runs in it, sorted. Only for checks: they are not
	// in the result.
	Programs []string `json:"-"`
	// Session means that someone who logged in started it. For checks too.
	Session bool `json:"-"`
	// CertifiedUntil is when the last certificate known for a domain ends, which may
	// not be the one in its attributes. Those of users do not count. For checks too.
	CertifiedUntil time.Time `json:"-"`
}

// Listen is a port as seen from the machine, not from inside a container.
type Listen struct {
	Address  string `json:"address"`
	Port     uint16 `json:"port"`
	Protocol string `json:"protocol"`
	// The others are omitted when they are not known: see exposure.go.
	Interface string `json:"interface,omitempty"`
	Reach     string `json:"reach,omitempty"`
	Firewall  string `json:"firewall,omitempty"`
	// LimitedTo holds the only interfaces and addresses that can reach it.
	LimitedTo []string `json:"limited_to,omitempty"`

	// Only for checks: they are not in the result.

	// Inside is the port in the container that it leads to, or 0.
	Inside uint16 `json:"-"`
	// Unsure means that a firewall is active, but not what it does with this port.
	Unsure bool `json:"-"`
}

// Firewall is a tool that filters what enters the machine, for one version of IP.
type Firewall struct {
	Tool       string         `json:"tool"`
	Family     string         `json:"family"`
	Active     bool           `json:"active"`
	Incoming   string         `json:"incoming,omitempty"`
	Incomplete bool           `json:"incomplete,omitempty"`
	BypassedBy []string       `json:"bypassed_by,omitempty"`
	Rules      []FirewallRule `json:"rules,omitempty"` // the first that matches wins
}

type FirewallRule struct {
	Action      string `json:"action"`
	Protocol    string `json:"protocol,omitempty"`
	Ports       string `json:"ports,omitempty"`
	SourcePorts string `json:"source_ports,omitempty"`
	From        string `json:"from,omitempty"`
	To          string `json:"to,omitempty"`
	Interface   string `json:"interface,omitempty"`
}

type Edge struct {
	ID         string     `json:"id"`
	From       string     `json:"from"`
	To         string     `json:"to"`
	Kind       string     `json:"kind"`
	Confidence string     `json:"confidence"`
	Domains    []string   `json:"domains,omitempty"`
	Evidence   []Evidence `json:"evidence"`
}

type Evidence struct {
	Collector string `json:"collector"`
	Detail    string `json:"detail"`
}

type Diagnostic struct {
	Level     string `json:"level"`
	Code      string `json:"code"`
	Collector string `json:"collector,omitempty"` // empty when correlation reports it
	Message   string `json:"message"`
}

const (
	servedBy    = "served_by"
	routesTo    = "routes_to"
	connectsTo  = "connects_to"
	dependsOn   = "depends_on"
	triggers    = "triggers"
	provides    = "provides"
	givesAccess = "gives_access_to"

	datastore = "datastore" // an attribute

	declared = "declared"
	inferred = "inferred"
	observed = "observed"
)

// sourced is a fact with the collector that found it.
type sourced[T fact.Fact] struct {
	fact      T
	collector string
}

type builder struct {
	index
	nodes map[string]*Node
	edges map[string]*Edge
	ports map[string]map[uint16]bool // by edge ID: those of the declared upstreams
	diags map[Diagnostic]bool

	resolved map[lookup]resolution
	behind   map[string]bool // IDs of nodes that a proxy leads to, itself included
	hostname string
	filters  map[string][]fact.Firewall // active ones, by family
}

// Build links facts found on the machine called hostname. keepAll keeps the units that are normally pruned.
func Build(sources []Source, hostname string, keepAll bool) Graph {
	b := builder{
		index: newIndex(sources),
		nodes: map[string]*Node{},
		edges: map[string]*Edge{},
		ports: map[string]map[uint16]bool{},
		diags: map[Diagnostic]bool{},

		resolved: map[lookup]resolution{},
		behind:   map[string]bool{},
		hostname: strings.ToLower(hostname),
		filters:  map[string][]fact.Firewall{},
	}
	b.checkFirewalls()
	b.addContainers()
	for _, u := range b.units {
		b.unit(u.Name).State = u.State
		if isCustom(u) {
			b.unit(u.Name).set("custom", "yes")
		}
	}
	b.addListeners()
	b.addVPNs()
	b.addRoutes()
	b.addReach()
	b.addDatastores()
	b.addDeployments()
	b.addGuests()
	b.addApps()
	b.addDetails()
	b.addCertificates()
	b.addDependencies()
	b.addConnections()
	b.addTriggers()
	b.addJobs()
	if n := len(b.undescribed); n > 0 {
		b.warn("unresolved_value", fmt.Sprintf("%d containers run processes, but no collector described them", n))
	}
	b.addPrograms()
	g := b.graph(0)
	g.prune = func(needed []string) Graph { return b.graph(b.prune(needed)) }
	if keepAll {
		return g
	}
	return g.Prune(nil)
}

// Prune drops what says little from a graph that has everything, except the nodes
// with these IDs. It can only be done once.
func (g Graph) Prune(needed []string) Graph { return g.prune(needed) }

// addPrograms creates no node: what is not one yet offers nothing.
func (b *builder) addPrograms() {
	for pid, p := range b.processes {
		before := len(b.nodes)
		n := b.owner(pid, false)
		if len(b.nodes) > before { // such as the session of a user
			delete(b.nodes, n.ID)
			continue
		}
		if n == nil {
			continue
		}
		n.Session = n.Session || p.Session
		if !slices.Contains(n.Programs, p.Name) {
			n.Programs = append(n.Programs, p.Name)
		}
	}
	for _, n := range b.nodes {
		slices.Sort(n.Programs)
	}
}

func (b *builder) warn(code, message string) {
	b.diags[Diagnostic{Level: "warning", Code: code, Message: message}] = true
}

func (b *builder) node(kind, key, name string) *Node {
	id := kind + ":" + key
	n := b.nodes[id]
	if n == nil {
		n = &Node{ID: id, Kind: kind, Name: name}
		b.nodes[id] = n
	}
	return n
}

func (b *builder) unit(name string) *Node { return b.node("unit", name, name) }

// container names those that a user runs without root after that user too: another
// one can have the same name.
func (b *builder) container(c fact.Container) *Node {
	key := c.Runtime + "/" + c.Name
	if c.User != "" {
		key = c.Runtime + "/" + c.User + "/" + c.Name
	}
	return b.node("container", key, c.Name)
}

// guest is a virtual machine or system container: "vm/100".
func (b *builder) guest(key string) *Node {
	_, name, _ := strings.Cut(key, "/")
	return b.node("guest", key, name)
}

func (b *builder) addContainers() {
	for _, c := range b.containers {
		n := b.container(c)
		n.State = c.State
		n.Attributes = map[string]string{"image": c.Image}
		if c.Health != "" {
			n.Attributes["health"] = c.Health
		}
		if c.Restarts > 0 {
			n.Attributes["restarts"] = strconv.Itoa(c.Restarts)
		}
		if len(c.Volumes) > 0 {
			n.Attributes["volumes"] = strings.Join(slices.Sorted(slices.Values(c.Volumes)), ",")
		}
		if c.Project != "" {
			n.Parent = b.node("project", c.Project, c.Project).ID
		}
		for _, p := range c.Ports {
			n.Listens = append(n.Listens, b.published(p, c))
		}
	}
}

// owner returns the node of a process, creating it if needed. It returns nil for
// an unknown process, and for a standalone one that offers nothing: with
// evenIdle, it gets a node all the same.
func (b *builder) owner(pid int, evenIdle bool) *Node {
	p, ok := b.processes[pid]
	if !ok {
		return nil
	}
	if c, ok := b.containers[p.ContainerID]; ok {
		return b.container(c)
	}
	if p.Guest != "" {
		return b.guest(p.Guest)
	}
	if a, ok := b.app(p); ok {
		return b.appNode(a)
	}
	if p.Unit != "" {
		return b.unit(p.Unit)
	}
	// All that is known of an undescribed container is counted in one diagnostic.
	// Its processes have the same names and ports as those of others.
	if p.ContainerID != "" && !evenIdle && !b.onMachine[pid] {
		return nil
	}
	port, ok := b.lowestPort(p)
	if ok {
		return b.node("process", p.Name+"@"+strconv.Itoa(int(port)), p.Name)
	}
	if !evenIdle {
		return nil
	}
	return b.node("process", p.Name, p.Name)
}

func (b *builder) addListeners() {
	for _, l := range b.listeners {
		if l.plumbing {
			continue
		}
		if n := b.owner(l.pid, false); n != nil && l.namespace == "" {
			n.Listens = append(n.Listens, b.listen(l))
		}
	}
}

func (b *builder) addRoutes() {
	for _, r := range b.routes {
		proxy := b.ref(r.fact.By)
		if proxy == nil {
			continue
		}
		for _, h := range r.fact.Hosts {
			b.through(b.node("domain", h, h), r.fact.Through)
			b.edge(b.node("domain", h, h), servedBy, proxy, declared, Evidence{r.collector, "route"})
		}
		for _, u := range r.fact.Upstreams {
			if u.Socket != "" {
				b.routeToSocket(proxy, r, u.Socket)
				continue
			}
			target := address(u)
			found := b.resolve(u, "tcp")
			for _, o := range found.owners {
				b.behind[b.ownerNode(o).ID] = true
			}
			switch {
			case found.ambiguous:
				b.warn("ambiguous_endpoint", fmt.Sprintf("%s routes to %s, which could be %s", proxy.Name, target, strings.Join(b.names(found.owners), " or ")))
				continue
			case found.external:
				b.route(proxy, b.node("external", target, target), r, target)
			case len(found.owners) == 0:
				b.warn("unresolved_value", fmt.Sprintf("%s routes to %s, %s", proxy.Name, target, b.nothing(u)))
			}
			for _, o := range found.owners {
				n := b.ownerNode(o)
				b.route(proxy, n, r, target)
				if o.silent {
					b.warn("unresolved_value", fmt.Sprintf("%s routes to %s, but %s does not listen on that port", proxy.Name, target, n.Name))
				}
			}
		}
	}
}

func (b *builder) route(proxy, target *Node, r sourced[fact.Route], detail string) {
	if e := b.edge(proxy, routesTo, target, declared, Evidence{r.collector, detail}); e != nil {
		e.Domains = append(e.Domains, r.fact.Hosts...)
		if _, port, err := net.SplitHostPort(detail); err == nil {
			if n, err := strconv.ParseUint(port, 10, 16); err == nil { // not a Unix socket
				b.expect(e, uint16(n))
			}
		}
	}
}

// expect records the port of a declared edge, for connections to confirm it.
func (b *builder) expect(e *Edge, port uint16) {
	if b.ports[e.ID] == nil {
		b.ports[e.ID] = map[uint16]bool{}
	}
	b.ports[e.ID][port] = true
}

// addDependencies links programs to the databases and the like that their
// environment names. Any other address there can be the public URL of the program
// itself, or a site mentioned by an image: it only counts if it leads to
// something on the machine other than a proxy.
func (b *builder) addDependencies() {
	proxies := map[*Node]bool{}
	for _, r := range b.routes {
		proxies[b.ref(r.fact.By)] = true
	}
	for _, d := range b.dependencies {
		client := b.ref(d.fact.From)
		// Compose files often give the variables of all services to each of them.
		if client == nil || client.Attributes[datastore] != "" {
			continue
		}
		if d.fact.To.Port == 0 {
			b.addNamed(client, d)
			continue
		}
		sure := d.fact.Protocol != "" && d.fact.Protocol != "http"
		found := b.resolve(d.fact.To, "tcp")
		var servers []*Node
		switch {
		case found.ambiguous:
			b.warn("ambiguous_endpoint", fmt.Sprintf("%s of %s could be %s", d.fact.Via, client.Name, strings.Join(b.names(found.owners), " or ")))
			continue
		case found.external && sure:
			target := address(d.fact.To)
			servers = append(servers, b.node("external", target, target))
		case len(found.owners) == 0 && !found.external && sure:
			b.warn("unresolved_value", fmt.Sprintf("%s of %s leads to port %d, %s", d.fact.Via, client.Name, d.fact.To.Port, b.nothing(d.fact.To)))
		}
		for _, o := range found.owners {
			if n := b.ownerNode(o); sure || !o.silent && !proxies[n] {
				servers = append(servers, n)
			}
		}
		for _, server := range servers {
			if e := b.edge(client, dependsOn, server, inferred, Evidence{d.collector, d.fact.Via}); e != nil {
				b.expect(e, d.fact.To.Port)
			}
		}
	}
}

// addNamed links a client to a database that a variable names without a port.
func (b *builder) addNamed(client *Node, d sourced[fact.Dependency]) {
	host := strings.ToLower(d.fact.To.Host)
	addr, _ := netip.ParseAddr(host)
	for _, c := range b.containersAt(b.namespace(d.fact.To.Vantage), host, addr) {
		server := b.ref(fact.Ref{Kind: fact.RefContainer, ID: c.ID})
		if server.Attributes[datastore] == "" {
			continue
		}
		if e := b.edge(client, dependsOn, server, inferred, Evidence{d.collector, d.fact.Via}); e != nil {
			b.expect(e, 0) // any
		}
	}
}

// address writes an endpoint. IPv4 inside IPv6, such as ::ffff:192.0.2.1, becomes
// IPv4: which of the two a program uses must not make two nodes of one server.
func address(e fact.Endpoint) string {
	host := e.Host
	if ip, err := netip.ParseAddr(host); err == nil {
		host = ip.Unmap().String()
	}
	return net.JoinHostPort(host, strconv.Itoa(int(e.Port)))
}

// nothing explains why no owner was found at an endpoint of the machine.
func (b *builder) nothing(e fact.Endpoint) string {
	ns := b.namespace(e.Vantage)
	if ns != "" && !b.inUse[place{ns, "tcp", 0}] {
		return "where no socket is visible"
	}
	for _, l := range b.index.at[place{ns, "tcp", e.Port}] {
		if l.pid == 0 {
			return "where the program that listens is hidden; run with --sudo"
		}
	}
	return "where nothing known listens"
}

// ref returns the node a fact is about. A proxy deserves one even if it was not
// seen listening.
func (b *builder) ref(r fact.Ref) *Node {
	switch r.Kind {
	case fact.RefUnit:
		return b.unit(r.ID)
	case fact.RefProcess:
		pid, _ := strconv.Atoi(r.ID)
		return b.owner(pid, true)
	case fact.RefContainer:
		if c, ok := b.containers[r.ID]; ok {
			return b.container(c)
		}
		// No collector described this container, but one of its processes is known.
		for _, pid := range slices.Sorted(maps.Keys(b.processes)) {
			if b.processes[pid].ContainerID == r.ID {
				return b.owner(pid, true)
			}
		}
	}
	return nil
}

func (b *builder) addConnections() {
	for _, c := range b.connections {
		// Both ends of a connection may be visible. The end with a listener is
		// the server; only the other one, the client, makes an edge. A server end
		// alone is a client outside the machine, which is left out: it could be a
		// visitor, or the scan itself.
		if b.isServer(c.fact) {
			continue
		}
		// docker-proxy carries on what a client of the machine started.
		if b.proxies[c.fact.PID] {
			continue
		}
		client := b.owner(c.fact.PID, false)
		_, known := b.processes[c.fact.PID]
		if !known {
			client = b.onlyContainer(c.fact.Local.Vantage)
		}
		if client == nil {
			continue
		}
		detail := address(c.fact.Remote)
		found := b.resolve(c.fact.Remote, c.fact.Protocol)
		if found.ambiguous {
			b.warn("ambiguous_endpoint", fmt.Sprintf("%s is connected to %s, which could be %s", client.Name, detail, strings.Join(b.names(found.owners), " or ")))
			continue
		}
		var servers []*Node
		// Short visits to sites change from one scan to the next.
		if found.external && known {
			servers = append(servers, b.node("external", detail, detail))
		}
		for _, o := range found.owners {
			servers = append(servers, b.ownerNode(o))
		}
		for _, server := range servers {
			evidence := Evidence{c.collector, "connection to " + detail}
			// A connection that confirms a declared link is not another one.
			confirmed := false
			for _, kind := range []string{routesTo, dependsOn} {
				if e := b.edges[edgeID(client, kind, server)]; e != nil && (b.ports[e.ID][c.fact.Remote.Port] || b.ports[e.ID][0]) {
					e.Confidence = observed
					e.Evidence = append(e.Evidence, evidence)
					confirmed = true
				}
			}
			if confirmed {
				continue
			}
			b.edge(client, connectsTo, server, observed, evidence)
		}
	}
}

// onlyContainer returns the container that has a namespace for itself, or nil. It
// tells who opened a connection when the process started after the others were
// listed.
func (b *builder) onlyContainer(vantage string) (only *Node) {
	ns := b.namespace(vantage)
	if ns == "" {
		return nil
	}
	for id, c := range b.containers {
		if c.PID == 0 || b.namespaces[id] != ns {
			continue
		}
		if only != nil {
			return nil
		}
		only = b.ref(fact.Ref{Kind: fact.RefContainer, ID: id})
	}
	return only
}

func (b *builder) addTriggers() {
	for _, u := range b.units {
		for _, t := range u.Triggers {
			b.edge(b.unit(u.Name), triggers, b.unit(t), declared, Evidence{b.unitCollector, "Triggers"})
		}
	}
}

func (b *builder) addDatastores() {
	for _, d := range b.datastores {
		if _, described := b.containers[d.At.ID]; d.At.Kind == fact.RefContainer && !described {
			continue // counted with the undescribed containers
		}
		n := b.ref(d.At)
		if n == nil {
			continue
		}
		if n.Attributes == nil {
			n.Attributes = map[string]string{}
		}
		// Several in one container. The facts are sorted, so this is too.
		engines := strings.Split(n.Attributes[datastore], ",")
		if engines[0] == "" {
			n.Attributes[datastore] = d.Engine
		} else if !slices.Contains(engines, d.Engine) {
			n.Attributes[datastore] += "," + d.Engine
		}
	}
}

// addDeployments gives containers the names that people know them by. A Compose
// project gets those that all its containers share.
func (b *builder) addDeployments() {
	of := map[string]map[string]string{} // by node
	for _, d := range b.deployments {
		n := b.ref(d.At)
		if n == nil {
			continue
		}
		if n.Attributes == nil {
			n.Attributes = map[string]string{}
		}
		of[n.ID] = map[string]string{}
		for name, value := range map[string]string{
			"managed_by": d.By, "managed_project": d.Project, "environment": d.Environment,
			"resource": d.Resource, "resource_type": d.Type,
		} {
			if value != "" {
				n.Attributes[name], of[n.ID][name] = value, value
			}
		}
	}
	shared := map[string]map[string]string{} // by project
	for _, c := range b.containers {
		if c.Project == "" {
			continue
		}
		mine := of[b.container(c).ID]
		if before, seen := shared[c.Project]; !seen {
			shared[c.Project] = maps.Clone(mine)
		} else {
			maps.DeleteFunc(before, func(name, value string) bool { return mine[name] != value })
		}
	}
	for project, attributes := range shared {
		if len(attributes) > 0 {
			b.node("project", project, project).Attributes = attributes
		}
	}
}

// through records how visitors come to a domain without an open port.
func (b *builder) through(domain *Node, name string) {
	if name == "" {
		return
	}
	if domain.Attributes == nil {
		domain.Attributes = map[string]string{}
	}
	names := strings.Split(domain.Attributes["through"], ",")
	if names[0] == "" {
		names = nil
	}
	names = append(names, name)
	slices.Sort(names)
	domain.Attributes["through"] = strings.Join(slices.Compact(names), ",")
}

func (b *builder) addJobs() {
	for _, j := range b.jobs {
		n := b.node("job", j.Source+"#"+j.Name, j.Name)
		n.Attributes = map[string]string{"schedule": j.Schedule, "user": j.User}
		if j.Backup != "" {
			n.Attributes[string(fact.Backup)] = j.Backup
		}
		if j.DDNS != "" {
			n.Attributes[string(fact.DDNS)] = j.DDNS
		}
	}
}

func edgeID(from *Node, kind string, to *Node) string { return from.ID + "|" + kind + "|" + to.ID }

// edge adds evidence to an edge, creating it if needed. A node has no edge to
// itself: it returns nil.
func (b *builder) edge(from *Node, kind string, to *Node, confidence string, ev Evidence) *Edge {
	if from == to {
		return nil
	}
	id := edgeID(from, kind, to)
	e := b.edges[id]
	if e == nil {
		e = &Edge{ID: id, From: from.ID, To: to.ID, Kind: kind, Confidence: confidence}
		b.edges[id] = e
	}
	e.Evidence = append(e.Evidence, ev)
	return e
}

// isCustom tells whether someone wrote a unit for this machine: those of packages are
// elsewhere.
func isCustom(u fact.Unit) bool { return strings.HasPrefix(u.Path, "/etc/systemd/system/") }

// background matches the units of packages that matter without any port or edge.
var background = regexp.MustCompile(`^(crowdsec|crowdsec-firewall-bouncer|fail2ban|wg-quick@.+)\.service$`)

// prune drops the units that neither listen nor have an edge, except databases,
// which may only have a Unix socket, and those that someone wrote for this
// machine. Triggering a unit only counts if that unit stays, or every stock timer
// would be kept.
func (b *builder) prune(needed []string) int {
	keep := map[string]bool{}
	for _, id := range needed {
		keep[id] = true
	}
	for _, e := range b.edges {
		if e.Kind != triggers {
			keep[e.From], keep[e.To] = true, true
		}
	}
	for id, n := range b.nodes {
		if n.Kind != "unit" || len(n.Listens) > 0 || n.Attributes[datastore] != "" {
			keep[id] = true
		}
	}
	for _, d := range b.details {
		if n := b.ref(d.fact.At); n != nil {
			keep[n.ID] = true
		}
	}
	for _, u := range b.units {
		if isCustom(u) || u.State != "dead" && background.MatchString(u.Name) {
			keep[b.unit(u.Name).ID] = true
		}
	}
	// Repeated, as a timer can trigger a unit that triggers another.
	for changed := true; changed; {
		changed = false
		for _, e := range b.edges {
			if e.Kind == triggers && keep[e.To] && !keep[e.From] {
				keep[e.From], changed = true, true
			}
		}
	}
	before := len(b.nodes)
	maps.DeleteFunc(b.nodes, func(id string, _ *Node) bool { return !keep[id] })
	maps.DeleteFunc(b.edges, func(_ string, e *Edge) bool { return !keep[e.From] || !keep[e.To] })
	return before - len(b.nodes)
}

// graph sorts everything, so that the same facts give the same output.
func (b *builder) graph(pruned int) Graph {
	g := Graph{Pruned: pruned, Firewalls: b.reportFirewalls(), Diagnostics: slices.Collect(maps.Keys(b.diags))}
	slices.SortFunc(g.Diagnostics, func(x, y Diagnostic) int {
		return cmp.Or(cmp.Compare(x.Code, y.Code), cmp.Compare(x.Message, y.Message))
	})
	for _, id := range slices.Sorted(maps.Keys(b.nodes)) {
		n := b.nodes[id]
		slices.SortFunc(n.Listens, func(x, y Listen) int {
			return cmp.Or(cmp.Compare(x.Port, y.Port), cmp.Compare(x.Protocol, y.Protocol), cmp.Compare(x.Address, y.Address), cmp.Compare(x.Interface, y.Interface))
		})
		n.Listens = slices.CompactFunc(n.Listens, func(x, y Listen) bool {
			return slices.Equal(x.LimitedTo, y.LimitedTo) && x.Address == y.Address && x.Port == y.Port && x.Protocol == y.Protocol &&
				x.Interface == y.Interface && x.Reach == y.Reach && x.Firewall == y.Firewall
		})
		g.Nodes = append(g.Nodes, *n)
	}
	for _, id := range slices.Sorted(maps.Keys(b.edges)) {
		e := b.edges[id]
		slices.Sort(e.Domains)
		e.Domains = slices.Compact(e.Domains)
		slices.SortFunc(e.Evidence, func(x, y Evidence) int {
			return cmp.Or(cmp.Compare(x.Collector, y.Collector), cmp.Compare(x.Detail, y.Detail))
		})
		e.Evidence = slices.Compact(e.Evidence)
		g.Edges = append(g.Edges, *e)
	}
	return g
}
