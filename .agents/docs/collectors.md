# Collectors

A collector is boxray's plugin unit. It knows one technology, reads it through a `Host`, and returns facts. It makes no conclusions about how things relate.

To add one, use the `add-collector` skill. This page is the reference.

## Contract

```go
package collector

import (
	"context"
	"errors"
	"time"

	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

type Collector interface {
	Info() Info
	Collect(ctx context.Context, in Input) (Result, error)
}

type Phase int

const (
	// Base collectors describe the machine. Input.Known is empty.
	Base Phase = iota
	// Service collectors inspect programs found by base collectors.
	Service
)

type Info struct {
	Name    string // lowercase, stable: used in flags and in the JSON output
	Summary string // one line, shown by `boxray collectors`
	Phase   Phase
}

type Input struct {
	Host   host.Host
	Known  []fact.Fact   // every fact from the Base phase; read-only
	Sample time.Duration // how long to watch connections; 0 means one snapshot
}

type Result struct {
	Facts       []fact.Fact
	Diagnostics []Diagnostic
}

type Level string

const (
	LevelInfo    Level = "info"
	LevelWarning Level = "warning"
)

type Diagnostic struct {
	Level   Level
	Code    string // stable and machine-readable, e.g. "permission_denied"
	Message string // for humans; no secrets
}

// ErrAbsent means the technology is not on this machine. It is not a failure.
var ErrAbsent = errors.New("not present on this host")
```

### Return values

| Situation | Return |
|---|---|
| Technology not found | `Result{}, ErrAbsent` |
| Everything read | facts, `nil` |
| Some parts unreadable | facts found so far plus one diagnostic per gap, `nil` |
| Nothing usable | whatever was found, and a wrapped error |

The runner derives a status for each collector, in this order:

| Status | When |
|---|---|
| `absent` | the error is `ErrAbsent` |
| `failed` | any other error, or a panic; facts returned with an error are kept |
| `partial` | at least one `warning` diagnostic |
| `ok` | otherwise; `info` diagnostics do not count |

A collector that does not return within a second of its time limit is left behind, and what it found is lost. A failure adds a diagnostic with the code `permission_denied`, `timeout` or `collector_failed`, without the error text, which could hold a secret.

Each collector has 60 seconds, plus the duration of `--sample`, applied through `ctx`. The runner recovers from panics and keeps going. A collector never logs and never exits the process.

## Checks

A collector that knows what can go wrong with its technology says so, by implementing `Checker`:

```go
type Checker interface {
	Collector
	Checks() []check.Check
}
```

```go
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "caddy_admin_open", Level: check.Critical,
		Message: "lets everyone change its configuration: its admin API is open.",
		Fix:     "Make it listen on localhost only, which is the default: admin localhost:2019.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return check.Runs(n, "caddy") && check.HasOpen(n, 2019)
		},
	}}
}
```

- Nothing else is needed: the result, `boxray diff` and the page show it. Translate `Message` and `Fix` in `frontend/src/i18n/messages/`; a test tells which are missing.
- `Node` runs for each node, `Machine` once. They see the finished graph: its nodes, links and firewalls, before pruning. They read nothing from the target.
- They run even when the collector is absent, but not when it failed or was skipped.
- Set `Absence` when it is about something that was *not* found, such as a backup. It then only runs with administrator rights, and if the collector read everything: "could not look" is not "nothing there". Name in `Needs` the other collectors that would have found it.
- `check.HasOpen` takes the ports as the program knows them, inside its container, and says nothing when a firewall is active but not understood.
- `Critical` is broken, or open to anyone who tries. `Warning` will break, or is probably not what was meant. `Info` can be on purpose, and is not shown in red. When in doubt, take the lower one: a false alarm costs more trust than a missing one.
- `Message` goes after the name of the node, and never changes: no value of the machine in it, so no secret either.
- `Fix` is something that a person does. boxray never changes anything.
- The same `Code` always has the same level and texts. If two collectors find the same thing on the same node, it is reported once.
- A technology without anything to check is listed, with the reason, in the test of `internal/collectors`.

## Facts

Facts are plain observations. If you need a type that is not here, ask the `architect` agent first.

```go
package fact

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

// Endpoint is an address as written or observed. It only has a meaning from
// somewhere: "localhost:3000" inside a container is that container.
type Endpoint struct {
	Host    string // IP, hostname or Docker DNS name
	Port    uint16
	Vantage string // container ID, or "" for the host network namespace
	// Socket is the path of a Unix socket, cleaned, instead of a host and a port. It
	// is in the file system of whoever names it.
	Socket string `json:",omitempty"`
}

type Process struct {
	PID         int
	PPID        int
	User        string
	Name        string // program name only, never the arguments
	Unit        string // systemd unit owning the cgroup, if any
	ContainerID string // container owning the cgroup, if any
	Guest       string // virtual machine or system container, as "vm/100" or "container/web"
	Session     bool   // someone who logged in started it, or a program that they started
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
	Network   string `json:",omitempty"` // the addresses that are next to it, as a CIDR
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
	// Listens are the addresses where the proxy accepts requests for this route:
	// an IP, or "*". Nil when any of them is not known.
	Listens []Endpoint `json:",omitempty"`
	// From holds the only addresses that the proxy itself lets in, as IPs or CIDRs: it
	// can list too many, never too few. Nil means anyone, or not known. Without any, no
	// one gets anything there, as from a redirection.
	From []string `json:",omitzero"`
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
	Backup   string // the backup tool that it runs, or ""
	DDNS     string // the tool or service for dynamic DNS that it runs, or ""
}

// Firewall is what one tool says about the traffic that enters the machine.
type Firewall struct {
	Tool     string // "ufw", "firewalld", "nftables" or "iptables"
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
	// By is the program that makes the interface, or the zero Ref.
	By Ref
	// Peers is how many machines can use it, or "" when it is not known.
	Peers string
	// Networks are its addresses, as CIDRs, when those of the interface do not tell.
	Networks []string `json:",omitempty"`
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

// Detail is something worth knowing about a program that needs no type of its own.
type Detail struct {
	At     Ref
	Name   DetailName
	Values []string // checked by the collector: names and numbers, never free text
}

type DetailName string

// The graph ignores a name that it does not know.
const (
	Jails         DetailName = "jails"          // of fail2ban
	Collections   DetailName = "collections"    // of CrowdSec
	Peers         DetailName = "peers"          // of a VPN: how many
	Shares        DetailName = "shares"         // directories offered to the network
	Backup        DetailName = "backup"         // the tool
	DDNS          DetailName = "ddns"           // the tool or service that keeps a domain on the address of the machine
	RootLogin     DetailName = "root_login"     // over SSH: "yes", "no" or "key_only"
	PasswordLogin DetailName = "password_login" // over SSH: "yes" or "no"
)

// Certificate is a TLS certificate that a tool keeps on the machine. Whether it is
// the one that visitors get is not known.
type Certificate struct {
	Names     []string // may start with "*."
	NotBefore time.Time
	NotAfter  time.Time // zero when it is not sure that the site uses this one
	Tool      string
	User      string // that obtained it without root, or ""
	// Isolated means that a service account or a container wrote it: what root has
	// comes first, then this, then what users have.
	Isolated bool
}

// Guest is a virtual machine or a system container, which has its own units.
type Guest struct {
	ID    string // as in Process.Guest: "100" or "web"
	Name  string
	Type  string // "vm" or "container"
	Tool  string // "libvirt", "proxmox", "lxc", "incus" or "lxd"
	State string // "running", "stopped", or "" when it is not known
}

// UnixSocket is a socket that a program listens on. Its path is in the file system
// of At, which another container does not share.
type UnixSocket struct {
	At   Ref
	Path string // cleaned, as in Endpoint.Socket
}

// App is a program that a process manager runs. All of them are in the unit of the
// manager, which says little.
type App struct {
	PID  int
	User string
	Name string
	By   string // "pm2" or "supervisor"
}

func (Process) isFact()    {}
func (Listener) isFact()   {}
func (Connection) isFact() {}
func (HostAddress) isFact() {}
func (Unit) isFact()       {}
func (Container) isFact()  {}
func (Route) isFact()      {}
func (Dependency) isFact() {}
func (Datastore) isFact()  {}
func (Job) isFact()        {}
func (Firewall) isFact()   {}
func (VPN) isFact()        {}
func (Deployment) isFact() {}
func (Detail) isFact() {}
func (Certificate) isFact() {}
func (Guest) isFact() {}
func (UnixSocket) isFact() {}
func (App) isFact() {}
```

## Host or container: `Instances`

The same proxy may run directly on the machine or in a container. Service collectors must not care. They ask for running instances and read each one through its own file system view:

```go
package collector

import (
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// Instance is one running copy of a program.
type Instance struct {
	Ref     fact.Ref // container if containerised, else unit, else process
	PID     int
	Vantage string  // pass it to every fact.Endpoint read from this instance
	FS      host.FS // the machine's files, or the container's
}

// Instances returns one entry per container, unit or standalone process whose
// program name is in names. Worker processes are folded into their parent.
func Instances(in Input, names ...string) []Instance {
	panic("see internal/collector/instances.go")
}
```

Always copy `Instance.Vantage` into endpoints. Forgetting it makes `localhost` in a container point at the machine, which produces a wrong graph that looks right.

A container using the host network has an empty `Vantage`.

If no runtime collector described the container, its `Ref` and `Vantage` are still set, but reading its files returns `errors.ErrUnsupported`.

Only running instances are inspected. A leftover `/etc/nginx` with no nginx process is not a proxy.

## Environment variables: `Dependencies`

`env.Dependencies` turns variables into `Dependency` facts, for containers and units. It reads URLs, and pairs such as `DB_HOST` and `DB_PORT`. Only the host, the port, the protocol and the name of the variable are kept.

- A URL with a `@` after its host is refused: a password that holds `/`, `?` or `#` would make its own start look like the host.
- `DB_HOST` without a port gives the port 0: the graph only links it to a container that is a known database.
- Names that usually hold the address of the program itself or of its clients are ignored, such as `APP_URL`, `FRONTEND_URL` or `CORS_ORIGINS`.
- A name that is not an ordinary identifier is refused too: it could be a value given by mistake.
- Not read: connection strings that are not URLs (`host=db password=...`), `mongodb+srv`, and what programs keep in their own files, such as the data sources of Grafana.

## Reverse proxies: `proxy.Collect`

Proxies that run in several instances, include files and name hosts all need the same care, so they share `proxy.Proxy`:

- `Collect` calls a function for each instance, fills `By` and `Vantage` of its routes, and turns errors and counts into diagnostics.
- `ReadFirst` and `Include` read files, with limits on their number, depth and size.
- `Host`, `Upstream` and `URL` accept valid names and addresses only, and count the others. Credentials in a URL are dropped.
- `Add` and `Expand` limit the total size of the routes and of expanded variables. Parsers stop when `Full` returns true.
- `Listen` records the ports that the configuration opens. A program started with another file, as in `nginx -c`, cannot be recognised by its arguments, which are never requested. If it listens on none of these ports, its routes are dropped with a diagnostic. So are they when several instances run and their sockets are hidden. `ExpectPorts` announces that a collector uses `Listen`, so that a configuration without any port counts as another one too.
- `Ports` gives the TCP ports of the instance, as far as they are visible.
- `Get` asks the API of that very instance, not of whoever answers on `localhost`.

## Owner of a process: `CgroupOwner`

`collector.CgroupOwner` turns the content of `/proc/<pid>/cgroup` into a unit or a container ID. A process in a container has no unit, even if that container runs systemd. Login sessions (`session-*.scope`) and user managers (`user@*.service`) are not units either: their processes stand alone. Nothing below `user@*.service` is believed, not even a container ID: users name those cgroups. `fact.AssignContainers` recognises containers by the PID of their main process instead.

## Registry

```go
package collectors

func All() []collector.Collector {
	return []collector.Collector{
		process.New(),
		socket.New(),
		// ...
		caddy.New(),
	}
}
```

Order has no effect on the result.

## V1 collectors

| Name | Phase | Source | Watch out for |
|---|---|---|---|
| `process` | Base | `ps` with `cgroup` output | Never request `args`. BusyBox `ps` lacks `cgroup`: processes then have no owner, and a diagnostic says so. |
| `socket` | Base | `ss` for listeners and connections, `ip addr` for the addresses of the machine | PIDs of other users need privileges. One script visits all container namespaces with `nsenter --net`; it only runs when elevated. Containers that share a namespace get the ID of one of them as `Vantage`. Docker's DNS shows up inside containers as `127.0.0.11`, owned by `dockerd`. Connections being closed count: Linux remembers them for a minute, without their process. With `--sample`, looks again every two seconds, and only adds connections of clients. |
| `systemd` | Base | `systemctl show` in one call for all units | Covers services, sockets and timers. `Description` and `ExecStart` are not requested: they can hold secrets. `Environment` is, and the files that running units name in `EnvironmentFiles` are read, but `env.Dependencies` only keeps addresses. |
| `docker` | Base | `docker inspect` in one call for all containers | `Config.Env` and labels hold secrets. `--format` selects the fields, and of the variables only those that can hold an address: URLs, and names such as `DB_HOST` and `DB_PORT`. `env.Dependencies` drops the rest of a URL. `Labels` only holds the labels that say where Traefik routes what, with the matchers of rules emptied unless they are about hosts and paths, and five labels of Coolify. If systemd listens for Docker while the daemon is stopped, `docker` is not run: it would start the daemon. The same goes for the `docker` of the package `podman-docker`, and for a Docker socket that links to that of Podman. Containers of a rootless daemon are read from its files, `~/.local/share/docker/containers/*/config.v2.json`, for users with a session: its socket could be anything. Another data directory is missed, and so is the network that a container shares. |
| `podman` | Base | `podman inspect`, with the format used for Docker | Of containers that other users run, the files of their storage only give the name, image and PID. For those of root: Podman creates its directories and database the first time it runs, so it is only run if `/run/libpod/alive` shows that it already did since the machine started. Stopped containers are missing until then. `--remote=false` ignores a `CONTAINER_HOST` that points to another machine. |
| `caddy` | Service | Admin API, then `autosave.json` | FrankenPHP is a Caddy, and read the same way. The admin API of a container is not reachable from the host. With several Caddys, only the one that listens on port 2019 is asked. `caddy adapt` is not used: it runs a program of the target, with another environment than that of the server. A custom `XDG_CONFIG_HOME` or admin address is missed. `remote_ip` and `client_ip` give `From`, also when a route refuses all others before the site; CEL expressions are not understood. |
| `nginx` | Service | Config files, following `include` | The files of Nginx Proxy Manager are found like any others; those of the LinuxServer images, such as SWAG, are under `/config`. `nginx -T` is not used: it runs the config test, which can touch log files. `upstream` blocks and variables with a single static value are resolved, `map` is not. `allow` and `deny` give `From` when they end with `deny all` everywhere in a server; `geo` and `if` are not understood. |
| `traefik` | Service | API on port 8080, else its files and the labels of containers | Where a site is served is only known from the API. Never asks for `/api/rawdata`, which holds password hashes. Without the API, files are found from `/etc/traefik/traefik.yml`. When the main configuration is in arguments, those under `/etc/traefik`, `/traefik/dynamic` and `/dynamic` are taken: this suits Coolify and Dokploy. Files that are Go templates are only read if they are valid as they are. `exposedByDefault` is not used: routes of containers without `traefik.enable` come with a diagnostic. Without a port in the labels, the lowest one that the image declares is used, as Traefik does. |
| `apache` | Service | Vhosts, `ProxyPass`, `ProxyPassMatch`, `RewriteRule [P]`, balancers | Debian, RHEL, Alpine and official image layouts differ. `IfModule` is assumed true. |
| `haproxy` | Service | `haproxy.cfg` and `conf.d` | Resolves `use_backend` and `default_backend`; ACLs on the `Host` header or TLS name give the hosts. Map files are not read. |
| `phpfpm` | Service | Files of pools | Only `listen` is read: pools also set variables, with passwords. Which pool gets a request does not matter, as all are one program. A web server in another container that shares the socket is not linked. |
| `cron` | Service | `/etc/crontab`, `/etc/cron.d`, user crontabs, names of the files in `/etc/cron.daily` and the like | Also `/etc/periodic` on Alpine. Only read where cron runs: Debian ships `/etc/cron.daily` without it. Jobs that `/etc/anacrontab` adds to those directories are not read. Command lines hold secrets: only the name of the program is kept, `unknown` when quotes are too nested to be sure, and never what follows a wrapper with options such as `sudo -u`. The second job of a file with the same program is called `name#2`. |
| `datastore` | Service | Program names from base facts, else names of images and units | Identify only. Never connect to a database. A program with a generic name, such as `java` or `beam.smp`, is only recognised by the exact name of its image or unit: RabbitMQ, Kafka, Elasticsearch. Brokers and object stores count too. |
| `cloudflared` | Service | `/config` of its metrics server | Gives the routes in use, whether they come from the dashboard or from a file. `config.yml` is not read: a tunnel managed from the dashboard ignores it, and only the arguments of the process tell which kind it is. Only the default ports, 20241 to 20245, are asked: `cloudflared access` forwards what it receives elsewhere. When the server does not answer, a diagnostic says that the domains are unknown. |
| `tailscale` | Service | `tailscale serve status --json` | `tailscale status` is not used: it lists other machines and the addresses of people. The state file holds private keys. Texts and paths that serve gives out are not kept. In a container, only a diagnostic. |
| `coolify` | Service | Labels of containers | Never its database or its `.env`. Versions that do not write `coolify.projectName` only give the type. The ID of an application changes at each deployment, as its container is named after the time. |
| `platform` | Service | Labels, networks and names of containers | Dokploy, CapRover, Dokku, CasaOS and Portainer. Except for Dokku and CasaOS, the container of the platform must be there too, as a name proves little. The path of a Compose project tells which platform wrote it, and is not kept. When two could match, the first wins, Portainer last. |
| `envoy` | Service | `/etc/envoy/envoy.yaml` | Static configuration only: what another server gives (xDS) is announced by a diagnostic. The admin API is not asked, as `/config_dump` also has keys and tokens. |
| `varnish` | Service | `/etc/varnish/default.vcl`, following `include` | Backends only: VCL is code, so which domain goes to which backend is not known. |
| `squid` | Service | `squid.conf`, following `include` | Parents of `cache_peer`, and `defaultsite` when it is in front of a site. The usual Squid, which lets clients go anywhere, has no route. The options of `cache_peer` can hold a password. |
| `ngrok` | Service | `/api/tunnels` of its web interface | On ports 4040 to 4049 only. The file of the agent holds its token and is not read. Not reachable in a container, where a diagnostic says that the domains are unknown. |
| `frpc` | Service | `frpc.toml`, `.yaml` or `.ini` in `/etc/frp`, `/usr/local/frp` or `/opt/frp` | The client of frp. A `subdomain` is under a domain that only the server knows. The server, `frps`, has no routes of its own. |
| `newt` | Service | Nothing but its process | The tunnel of Pangolin gets its routes from the server and keeps no copy: a diagnostic says that they are missing. |
| `backup` | Service | Names of units and images | Only tools that do nothing else than backups: a script called `backup.sh` is not recognised, nor is rsync. The jobs of cron are marked by `cron`, with the same list, `collector.BackupName`: `restic-backup.sh` is recognised. |
| `ddns` | Service | Names of units, images and programs | Tools for dynamic DNS, such as ddclient, inadyn or DuckDNS. Their configuration holds tokens and is not read, so which domain they update is not known. The jobs of cron are marked by `cron`, also when they call the address of a service with curl, or a script in a directory such as `duckdns`. A container is known by its image, not by its own name. What a script with another name does is not seen, nor is what a router or a proxy updates itself. |
| `manager` | Service | `~/.pm2/pids`, configuration of Supervisor | Commands of PM2 and Supervisor are not run. A PID in a file is only believed if that process is a child of the manager. In cluster mode, the ports of PM2 stay with its unit. Supervisor keeps no PIDs: its programs are found by command, when only one has it. Not in containers. |
| `fail2ban` | Service | `fail2ban-client status` | Root only. Names of jails, not who is banned. |
| `crowdsec` | Service | Names of the files in `/etc/crowdsec/collections` | Bouncers are in its database, which is not read. |
| `wireguard` | Service | Interfaces, `wg show all peers` | Interfaces called `wg…`, or of a `wg-quick` unit. The command only runs when there is one: it would load the kernel module. Interfaces inside containers, as with wg-easy, are missed. |
| `openvpn` | Service | Configuration of the unit, such as `/etc/openvpn/server/NAME.conf` | Only `dev`, `server` and `server-ipv6` are read, as the file can hold keys. Usually needs `--sudo`; without it, the only `tun` interface is taken when a single OpenVPN runs. With `dev tun`, the network tells which interface it is. Who is connected is not read: the status file names people. Not in containers. |
| `sshd` | Service | `sshd_config`, following `Include` | `sshd -T` is not used, as it reads the private keys. Options given as arguments and `Match` blocks are not applied; a diagnostic tells about the latter. Nothing when systemd starts the server on demand and nobody is connected. |
| `share` | Service | `/etc/exports`, `/etc/samba/smb.conf` | Names only, not who may use them. Files that `smb.conf` includes are not read. |
| `certificate` | Service | Certificates of certbot, acme.sh and Caddy | Also in the containers of Nginx Proxy Manager and SWAG. Those of Caddy are in the home of its user, or `/data/caddy` in a container, and usually need `--sudo`. Keys are never opened, so what Traefik obtains is not read: they share a file. |
| `guest` | Service | Names of files of Proxmox, libvirt, LXC, Incus and LXD | `virsh` is not used: it can start a daemon. Running means that a process belongs to it. The state of virtual machines of Incus is not known. What runs inside is not looked at. |
| `nftables` | Service | `nft -j -t list ruleset` | Root only, and only when `nftables.service` loaded rules. A packet goes through every chain for incoming traffic: with two that decide, a jump, a named set or a condition that is not about ports and addresses, the firewall is `Incomplete`. The tables of fail2ban and CrowdSec are skipped. A chain for forwarded traffic may filter the ports of Docker, which are then unknown. |
| `iptables` | Service | Files that `netfilter-persistent.service` or `iptables.service` loads | `iptables-save` is not used, as it loads modules. Rules added since are missed. A jump to another chain, except those of fail2ban, makes it `Incomplete`. |
| `firewalld` | Service | `firewall-cmd --list-all-zones`, files of services | Root only: the daemon knows in which zone each interface is. Zones become rules by source, then by interface, then those of the default zone. Rich rules, policies, direct rules, redirected ports and sets of addresses make it `Incomplete`. |
| `ufw` | Service | `/etc/ufw`, `/etc/default/ufw` | Rules are only readable by root. What the files say, not what the kernel loaded: `before.init`, bans of fail2ban and `dockerd --iptables=false` are missed. In `before.rules` and `after.rules`, stock lines and simple rules are understood; any other makes the firewall `Incomplete`, as do another active firewall and a `ufw.service` that is not started. Comments are free text and dropped. |

When a value cannot be resolved statically (an nginx variable, a regex host), emit what is certain and add an `unresolved_value` diagnostic. Never guess.

## Diagnostic codes

`permission_denied`, `command_missing`, `unsupported_output`, `parse_error`, `unresolved_value`, `timeout`, `collector_failed`, `not_running`. The graph builder adds `ambiguous_endpoint`, and also uses `unresolved_value`. Reuse these before adding one.

The page translates each message: add a new or changed one to every file of `frontend/src/i18n/messages/`, with its `%s` and `%d`. `go test ./frontend` says what is missing.
