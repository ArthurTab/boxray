// Package fact holds the observations that collectors emit.
package fact

import "strconv"

// Fact is sealed: only this package defines fact types.
type Fact interface{ isFact() }

// Ref points at the thing a fact is about.
type Ref struct {
	Kind RefKind
	ID   string // PID in decimal, unit name, or full container ID
}

type RefKind string

const (
	RefProcess   RefKind = "process"
	RefUnit      RefKind = "unit"
	RefContainer RefKind = "container"
)

// ProcessRef points at a process.
func ProcessRef(pid int) Ref { return Ref{Kind: RefProcess, ID: strconv.Itoa(pid)} }

// Endpoint is an address as written or observed. It only has a meaning from
// somewhere: "localhost:3000" inside a container is that container.
type Endpoint struct {
	Host    string // IP, hostname or Docker DNS name
	Port    uint16
	Vantage string // container ID, or "" for the host network namespace
}

type Process struct {
	PID         int
	PPID        int
	User        string
	Name        string // program name only, never the arguments
	Unit        string // systemd unit owning the cgroup, if any
	ContainerID string // container owning the cgroup, if any
	Guest       string // virtual machine or system container, as "vm/100" or "container/web"
}

type Listener struct {
	Endpoint Endpoint
	Protocol string // "tcp" or "udp"
	PID      int    // 0 when permissions hide it
	// Interface is the only one that the socket is bound to, or "" for any.
	Interface string
}

type Connection struct {
	Local    Endpoint
	Remote   Endpoint
	Protocol string // "tcp" or "udp"
	PID      int    // 0 when permissions hide it
}

// HostAddress is an address of the machine itself, on any interface. The
// gateways of container networks are among them.
type HostAddress struct {
	IP        string
	Interface string
}

type Unit struct {
	Name     string // no description: that of a transient unit is its command line
	State    string
	MainPID  int
	Triggers []string // units activated by this timer or socket
	Path     string   // of its file
}

type Container struct {
	ID       string // for a rootless one, after the name of its user and "/"
	Name     string
	User     string // that runs it without root, or ""
	Image    string
	Runtime  string // "docker" or "podman"
	State    string
	PID      int    // host PID of the main process; 0 when stopped
	Project  string // Compose project
	Service  string // Compose service
	Ports    []PortMapping
	Networks []Network
	HostNet  bool
	NetOf    string   // ID of the container whose network it uses instead of its own
	Exposed  []uint16 // TCP ports that the image declares, published or not
	Health   string   // "starting", "healthy", "unhealthy", or "" without a check
	Restarts int      // by its restart policy
	Volumes  []string // named volumes, and paths of the machine
	// Labels can hold secrets. Runtime collectors fill it from an allowlist, for
	// service collectors only. It is never written to the report.
	Labels map[string]string
}

type PortMapping struct {
	HostIP        string
	HostPort      uint16
	ContainerPort uint16
	Protocol      string
}

type Network struct {
	Name    string
	IP      string
	Aliases []string
}

// Route is one rule of a reverse proxy.
type Route struct {
	By        Ref      // the proxy
	Hosts     []string // empty means any host
	Path      string
	Upstreams []Endpoint
	// Through names the network that brings visitors to the proxy without an open
	// port, such as "cloudflare_tunnel", or "".
	Through string
}

// Dependency is a declared link, e.g. found in DATABASE_URL.
type Dependency struct {
	From     Ref
	To       Endpoint
	Protocol string // "postgres", "redis", "http"..., or "" when it is not known
	Via      string // name of the variable or setting, never its value
}

type Datastore struct {
	At     Ref
	Engine string
}

type Job struct {
	Name     string
	Schedule string
	User     string
	Program  string // program name only, never the arguments
	Source   string // file it was declared in
}

// Firewall is what one tool says about the traffic that enters the machine.
type Firewall struct {
	Tool     string // "ufw"
	Family   string // "ipv4" or "ipv6"
	Active   bool   // as configured
	Incoming string // what happens without a matching rule: "allow", "deny", "reject", or "" when unknown
	Rules    []FirewallRule
	// Incomplete means that something else than Rules can decide: nothing can be
	// concluded about a port.
	Incomplete bool
	// Bypass names the container runtimes whose published ports skip the rules.
	Bypass []string
}

// FirewallRule is a rule for incoming traffic. The first that matches wins.
type FirewallRule struct {
	Action      string // "allow", "deny", "reject" or "limit"
	Protocol    string // "tcp", "udp"..., or "" for any
	Ports       string // "22", "80,443", "6000:6007", or "" for any
	SourcePorts string // the same
	From        string // an IP or a CIDR, or "" for any
	To          string // the same
	Interface   string // that the traffic comes from, or "" for any
}

// VPN is a private network that the machine is part of.
type VPN struct {
	Tool      string
	Interface string
	Exempt    bool // its tool may let traffic in before the firewall looks at it
}

// Deployment says which platform manages a container, and under what names.
type Deployment struct {
	At          Ref
	By          string // "coolify"
	Project     string
	Environment string
	Resource    string
	Type        string // "application", "database", "service"..., as the platform calls it
}

func (Process) isFact()     {}
func (Listener) isFact()    {}
func (Connection) isFact()  {}
func (HostAddress) isFact() {}
func (Unit) isFact()        {}
func (Container) isFact()   {}
func (Route) isFact()       {}
func (Dependency) isFact()  {}
func (Datastore) isFact()   {}
func (Job) isFact()         {}
func (Firewall) isFact()    {}
func (VPN) isFact()         {}
func (Deployment) isFact()  {}
