// Package proxy has what collectors of reverse proxies share.
package proxy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// Proxy gathers what the configuration of one reverse proxy says. Collectors
// fill it with Add, Host, Upstream, URL and Include, which count what they
// cannot use instead of failing; Collect turns the counts into
// diagnostics.
type Proxy struct {
	Instance collector.Instance

	in        collector.Input
	instances []collector.Instance // all those of this program
	notes     []collector.Diagnostic

	routes     []fact.Route
	size       int // see maxRoutes
	sockets    int // upstreams that are Unix sockets
	unresolved int // values known only at run time
	denied     int // files
	missing    int // files

	ports   map[uint16]bool // that the configuration opens
	anyPort bool            // some are not known
	hidden  bool            // who listens on the port of the API is not known
	guessed bool            // the configuration came from there

	files map[string][]byte // already read, by path
	bytes int               // of configuration, each inclusion counted

	expanded int // bytes that Expand produced
}

const (
	// maxRoutes limits the hosts and upstreams of all routes together. Nested
	// blocks repeat the hosts of their parents: without a limit, 100 KB of
	// configuration written by a local user could exhaust the memory of the
	// machine.
	maxRoutes = 20_000
	// maxTotal is the same for all instances together, whose number a user
	// controls too.
	maxTotal = 5 * maxRoutes
	// maxDepth limits includes inside includes, and so stops cycles.
	maxDepth = 16
	maxFiles = 2000
	// maxBytes limits all files together. Parsed, they take far more memory.
	maxBytes = 4 << 20
)

// Collect runs read for each instance of the named programs. An error
// means that nothing could be read; what p holds is kept in any case.
func Collect(ctx context.Context, in collector.Input, read func(ctx context.Context, p *Proxy) error, names ...string) (collector.Result, error) {
	var res collector.Result
	instances := collector.Instances(in, names...)
	if len(instances) == 0 {
		return res, collector.ErrAbsent
	}
	total := 0
	for _, inst := range instances {
		if total > maxTotal {
			res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
				Level: collector.LevelWarning, Code: "parse_error", Message: names[0] + ": there are too many routes, some instances were not read",
			})
			break
		}
		p := Proxy{Instance: inst, in: in, instances: instances}
		err := read(ctx, &p)
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		ran := p.matches()
		if err != nil && len(p.ports) == 0 {
			ran = yes // the error says more
		}
		if ran != yes {
			p = Proxy{}
		}
		total += min(p.size, maxRoutes)
		// What is missing could open a site to more people, and anyone can answer on a
		// port whose owner is hidden.
		partial := err != nil || p.denied > 0 || p.missing > 0 || p.unresolved > 0 || p.guessed || p.Full()
		for _, r := range p.routes {
			r.By = inst.Ref
			for i := range r.Upstreams {
				r.Upstreams[i].Vantage = inst.Vantage
			}
			if partial {
				r.Listens, r.From = nil, nil
			}
			for i := range r.Listens { // routes can share them
				r.Listens[i].Vantage = inst.Vantage
			}
			res.Facts = append(res.Facts, r)
		}

		where := names[0] + " in " + describe(in.Known, inst.Ref) + ": "
		diagnose := func(level collector.Level, code, message string) {
			res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{Level: level, Code: code, Message: where + message})
		}
		// Never the text of an error, which could quote the configuration.
		switch {
		case ran == unknown:
			diagnose(collector.LevelWarning, "permission_denied", "its sockets are hidden, so whether it uses the usual configuration is not known; run with --sudo")
		case ran == no:
			diagnose(collector.LevelWarning, "unresolved_value", "it does not listen on the ports of the usual configuration, and probably uses another one")
		case err == nil:
		case errors.Is(err, fs.ErrPermission):
			diagnose(collector.LevelWarning, "permission_denied", "its configuration is not readable")
		case errors.Is(err, errors.ErrUnsupported):
			diagnose(collector.LevelWarning, "unresolved_value", "the files of this container cannot be read")
		case errors.Is(err, fs.ErrNotExist):
			diagnose(collector.LevelWarning, "unresolved_value", "its configuration is not at any of the usual places")
		default:
			diagnose(collector.LevelWarning, "parse_error", "its configuration was not fully understood")
		}
		if p.size > maxRoutes {
			diagnose(collector.LevelWarning, "parse_error", "its configuration is too large, some routes are missing")
		}
		for _, n := range p.notes {
			diagnose(n.Level, n.Code, n.Message)
		}
		if p.denied > 0 {
			diagnose(collector.LevelWarning, "permission_denied", fmt.Sprintf("%d of its configuration files are not readable", p.denied))
		}
		if p.missing > 0 {
			diagnose(collector.LevelWarning, "unresolved_value", fmt.Sprintf("%d of its configuration files could not be found or included", p.missing))
		}
		if p.unresolved > 0 {
			diagnose(collector.LevelWarning, "unresolved_value", fmt.Sprintf("%d hosts or upstreams depend on values known only at run time", p.unresolved))
		}
		if p.sockets > 0 {
			diagnose(collector.LevelInfo, "unresolved_value", fmt.Sprintf("%d upstreams are Unix sockets: only those of PHP-FPM are linked to a program", p.sockets))
		}
	}
	return res, nil
}

// describe names an instance in a diagnostic. PIDs and container IDs would
// differ at each scan.
func describe(known []fact.Fact, ref fact.Ref) string {
	if ref.Kind == fact.RefUnit {
		return ref.ID
	}
	for _, f := range known {
		if c, ok := f.(fact.Container); ok && ref.Kind == fact.RefContainer && c.ID == ref.ID {
			return "container " + c.Name
		}
	}
	return "a " + string(ref.Kind)
}

// Add keeps a route, unless there are too many. By and Vantage are filled later.
func (p *Proxy) Add(r fact.Route) {
	// The graph repeats the hosts for each upstream.
	p.size += 1 + len(r.Upstreams) + len(r.Hosts)*max(1, len(r.Upstreams))
	if !p.Full() {
		p.routes = append(p.routes, r)
	}
}

// Full tells that Add ignores routes from now on. Recursive parsers must stop.
func (p *Proxy) Full() bool { return p.size > maxRoutes }

// Routes returns what Add kept.
func (p *Proxy) Routes() []fact.Route { return p.routes }

// ExpectPorts announces that the collector calls Listen for all ports that the
// configuration opens. None at all is then suspicious too.
func (p *Proxy) ExpectPorts() { p.ports = map[uint16]bool{} }

// Listen records an address that the configuration opens: "port", "host:port",
// or "host" when defaultPort is not 0.
func (p *Proxy) Listen(address string, defaultPort uint16) {
	if strings.HasPrefix(address, "unix") || strings.HasPrefix(address, "/") {
		return
	}
	portText := address
	if i := strings.LastIndexByte(address, ':'); i >= 0 && !strings.HasSuffix(address, "]") {
		portText = address[i+1:]
	} else if defaultPort != 0 && strings.ContainsAny(address, ".:*") {
		portText = strconv.Itoa(int(defaultPort)) // an IP address alone
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil || port == 0 {
		p.anyPort = true
		return
	}
	if p.ports == nil {
		p.ports = map[uint16]bool{}
	}
	p.ports[uint16(port)] = true
}

// maxListens limits what each route repeats.
const maxListens = 16

// Addresses reads those that a route is served on, for fact.Route.Listens: "port",
// ":port", "host:port", or "host" when defaultPort is not 0. It returns nil unless
// all are understood: a site must not look private because of one that is not.
func Addresses(list []string, defaultPort uint16) (found []fact.Endpoint) {
	for _, s := range list {
		name, portText, err := net.SplitHostPort(s)
		if i := strings.LastIndexByte(s, ':'); err != nil && defaultPort == 0 && i >= 0 && !strings.Contains(s, "[") {
			name, portText = s[:i], s[i+1:] // ":::443", as HAProxy accepts
		} else if err != nil {
			name, portText = strings.Trim(s, "[]"), strconv.Itoa(int(defaultPort))
			if _, err := strconv.ParseUint(s, 10, 16); err == nil {
				name, portText = "", s
			}
		}
		port, err := strconv.ParseUint(portText, 10, 16)
		if err != nil || port == 0 {
			return nil
		}
		if name == "" {
			name = "*"
		}
		if ip, err := netip.ParseAddr(name); err == nil {
			name = ip.String()
		} else if name != "*" {
			return nil
		}
		e := fact.Endpoint{Host: name, Port: uint16(port)}
		if !slices.Contains(found, e) {
			found = append(found, e)
		}
		if len(found) > maxListens {
			return nil
		}
	}
	return found
}

// maxSources limits those of a route. More are likely the network of a CDN.
const maxSources = 16

// Sources checks the IPs and CIDRs that a proxy lets in, for fact.Route.From. It
// returns nil, which means anyone, when one is not understood or there are too many.
func Sources(list []string) []string {
	found := []string{}
	for _, s := range list {
		if ip, err := netip.ParseAddr(s); err == nil {
			s = ip.WithZone("").String()
		} else if p, err := netip.ParsePrefix(s); err == nil {
			s = p.Masked().String()
		} else {
			return nil
		}
		if !slices.Contains(found, s) {
			found = append(found, s)
		}
		if len(found) > maxSources {
			return nil
		}
	}
	return found
}

// FewSources tells whether a list of IPs and CIDRs leaves out most of the Internet.
func FewSources(list []string) bool {
	return !slices.ContainsFunc(list, func(s string) bool {
		if _, err := netip.ParseAddr(s); err == nil {
			return false
		}
		p, err := netip.ParsePrefix(s)
		return err != nil || p.Bits() < 8 && p.String() != "fc00::/7"
	})
}

// EitherSources joins those of two ways to the same content.
func EitherSources(a, b []string) []string {
	if a == nil || b == nil {
		return nil
	}
	return Sources(slices.Concat(a, b))
}

// OpenTo completes the routes that were added after the first n.
func (p *Proxy) OpenTo(n int, from []string) {
	for i := range p.routes[n:] {
		p.routes[n+i].From = from
	}
}

// ServedOn completes the routes that were added after the first n.
func (p *Proxy) ServedOn(n int, listens []fact.Endpoint) {
	for i := range p.routes[n:] {
		p.routes[n+i].Listens = listens
	}
}

// matches tells whether the instance can be running the configuration that was
// read. Another file can be given as an argument, which boxray never asks for,
// but then the process usually listens on other ports. When its sockets are
// hidden, only an instance that is alone on the machine is trusted.
func (p *Proxy) matches() answer {
	incomplete := p.denied > 0 || p.missing > 0 || p.Full()
	if p.ports == nil || p.anyPort || len(p.ports) == 0 && incomplete {
		return yes
	}
	visible := false
	for _, l := range p.listeners() {
		if p.ports[l.Endpoint.Port] {
			return yes
		}
		visible = true
	}
	if visible {
		return no
	}
	onMachine := 0
	for _, i := range p.instances {
		if i.Ref.Kind != fact.RefContainer {
			onMachine++
		}
	}
	if p.Instance.Ref.Kind == fact.RefContainer || onMachine == 1 {
		return yes
	}
	return unknown
}

type answer int

const (
	unknown answer = iota
	no
	yes
)

// listeners returns the TCP listeners of the instance. A worker can hold them
// instead of its parent.
func (p *Proxy) listeners() (found []fact.Listener) {
	processes := map[int]fact.Process{}
	for _, f := range p.in.Known {
		if f, ok := f.(fact.Process); ok {
			processes[f.PID] = f
		}
	}
	mine := func(pid int) bool {
		for range len(processes) {
			if pid == p.Instance.PID {
				return true
			}
			child, ok := processes[pid]
			if !ok || processes[child.PPID].Name != child.Name {
				return false
			}
			pid = child.PPID
		}
		return pid == p.Instance.PID
	}
	for _, f := range p.in.Known {
		if l, ok := f.(fact.Listener); ok && l.Protocol == "tcp" && mine(l.PID) {
			found = append(found, l)
		}
	}
	return found
}

// Ports returns the TCP ports on which the instance listens, as far as they are
// visible.
func (p *Proxy) Ports() (ports []uint16) {
	for _, l := range p.listeners() {
		ports = append(ports, l.Endpoint.Port)
	}
	slices.Sort(ports)
	return slices.Compact(ports)
}

// address returns where, from the machine, the instance answers on a port, or
// "". It avoids asking another program or instance: a stranger can listen on the
// same port of another address, such as [::1].
func (p *Proxy) address(port uint16) string {
	const loopback = "127.0.0.1"
	join := func(host string) string { return net.JoinHostPort(host, strconv.Itoa(int(port))) }

	mine := p.listeners()
	i := slices.IndexFunc(mine, func(l fact.Listener) bool { return l.Endpoint.Port == port })
	if i < 0 && len(mine) > 0 {
		return "" // its sockets are visible, and this is not one
	}
	if p.Instance.Vantage != "" {
		if i >= 0 {
			if ip, err := netip.ParseAddr(mine[i].Endpoint.Host); err == nil && ip.IsLoopback() {
				return "" // only reachable from inside
			}
		}
		for _, f := range p.in.Known {
			if c, ok := f.(fact.Container); ok && c.ID == p.Instance.Ref.ID {
				for _, n := range c.Networks {
					if _, err := netip.ParseAddr(n.IP); err == nil {
						return join(n.IP)
					}
				}
			}
		}
		return ""
	}
	if i >= 0 {
		host := mine[i].Endpoint.Host
		if ip, err := netip.ParseAddr(host); err != nil || ip.IsUnspecified() {
			host = loopback
		}
		return join(host)
	}
	// The owner is hidden: only trust it when there is no choice.
	for _, f := range p.in.Known {
		switch f := f.(type) {
		case fact.Listener:
			if f.Endpoint.Port == port && f.Endpoint.Vantage == "" && f.Protocol == "tcp" && f.PID != 0 {
				return ""
			}
		case fact.Container: // docker-proxy may be hidden, or not used
			if slices.ContainsFunc(f.Ports, func(m fact.PortMapping) bool { return m.HostPort == port && m.Protocol == "tcp" }) {
				return ""
			}
		}
	}
	onMachine := 0
	for _, i := range p.instances {
		if i.Vantage == "" {
			onMachine++
		}
	}
	if onMachine != 1 {
		return ""
	}
	p.hidden = true
	return join(loopback)
}

// Get asks the API of the instance on one of its ports. It only sends GET: such
// an API can also reconfigure the server. name goes in the Host header.
func (p *Proxy) Get(ctx context.Context, port uint16, name, pathAndQuery string) ([]byte, error) {
	address := p.address(port)
	if address == "" {
		return nil, fmt.Errorf("no API: %w", fs.ErrNotExist)
	}
	client := http.Client{
		Timeout: 5 * time.Second,
		Transport: &http.Transport{
			DialContext:       func(ctx context.Context, _, address string) (net.Conn, error) { return p.in.Host.Dial(ctx, address) },
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+pathAndQuery, nil)
	if err != nil {
		return nil, err
	}
	req.Host = net.JoinHostPort(name, strconv.Itoa(int(port)))
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err == nil && len(data) > maxBytes {
		err = host.ErrTooLarge
	}
	p.guessed = p.guessed || err == nil && p.hidden
	return data, err
}

// Warn adds an unresolved_value diagnostic. The message must not quote the
// configuration.
func (p *Proxy) Warn(message string) { p.note(collector.LevelWarning, message) }

// Inform is Warn for what is probably fine.
func (p *Proxy) Inform(message string) { p.note(collector.LevelInfo, message) }

func (p *Proxy) note(level collector.Level, message string) {
	p.notes = append(p.notes, collector.Diagnostic{Level: level, Code: "unresolved_value", Message: message})
}

// Unresolved counts a value that only exists at run time.
func (p *Proxy) Unresolved() { p.unresolved++ }

// hostPattern accepts names, wildcards and IP addresses, in any alphabet. It
// rejects variables and placeholders such as {env.DOMAIN}, and user:password@host.
var hostPattern = regexp.MustCompile(`^[\p{L}\p{N}._*:-]+$`)

// maxName is the longest name that DNS allows.
const maxName = 253

// Host checks a host that a proxy answers to.
func (p *Proxy) Host(s string) (host string, ok bool) {
	if len(s) > maxName || !hostPattern.MatchString(s) {
		p.unresolved++
		return "", false
	}
	return strings.ToLower(s), true
}

var socketPath = regexp.MustCompile(`^/[\w./@+-]{1,107}$`)

// SocketPath cleans the path of a Unix socket, written as "/run/x.sock",
// "unix:/run/x.sock:/uri", "unix//run/x.sock" or "unix:///run/x.sock". It returns ""
// for one that is relative, abstract, or holds a variable.
func SocketPath(s string) string {
	s = strings.TrimPrefix(strings.TrimPrefix(s, "unix"), ":")
	s, _, _ = strings.Cut(s, ":")
	if !strings.HasPrefix(s, "/") {
		return ""
	}
	s = path.Clean(s)
	if rest, ok := strings.CutPrefix(s, "/var/run/"); ok { // a link, everywhere
		s = "/run/" + rest
	}
	if !socketPath.MatchString(s) {
		return ""
	}
	return s
}

// Upstream parses "host:port", "[::1]:port", ":port", or "host" when
// defaultPort is not 0. Without a host, it is the machine or container itself. Of a
// Unix socket, the endpoint only has the path.
func (p *Proxy) Upstream(address string, defaultPort uint16) (e fact.Endpoint, ok bool) {
	if strings.HasPrefix(address, "unix") && strings.Contains(address, "/") || strings.HasPrefix(address, "/") {
		p.sockets++
		e.Socket = SocketPath(address)
		return e, e.Socket != ""
	}
	name, portText, err := net.SplitHostPort(address)
	if err != nil {
		name, portText = strings.Trim(address, "[]"), strconv.Itoa(int(defaultPort))
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if name == "" {
		name = "localhost"
	}
	// With several colons, only an address: the rest of anything else could be a
	// password.
	if _, notIP := netip.ParseAddr(name); notIP != nil && strings.Contains(name, ":") {
		p.unresolved++
		return e, false
	}
	if err != nil || port == 0 || len(name) > maxName || !hostPattern.MatchString(name) {
		p.unresolved++
		return e, false
	}
	return fact.Endpoint{Host: strings.ToLower(name), Port: uint16(port)}, true
}

// reference matches "http://localhost:3000$1", where what the reference stands for
// starts with a slash. Not after "@": the digits would be those of a password.
var reference = regexp.MustCompile(`(?i)^([a-z0-9]+://[^/?#@$]*:\d+)\$[^@]*$`)

// URL parses an upstream such as "http://host:port/path". Only the host and the
// port are kept: the rest can hold secrets.
func (p *Proxy) URL(s string) (e fact.Endpoint, ok bool) {
	scheme, rest, found := strings.Cut(s, "://")
	if found && strings.HasPrefix(rest, "unix:") {
		return p.Upstream(rest, 0)
	}
	s = reference.ReplaceAllString(s, "$1")
	authority, ok := Authority(s)
	if _, err := url.Parse(s); !ok || err != nil {
		p.unresolved++
		return e, false
	}
	defaultPort := map[string]uint16{"http": 80, "ws": 80, "h2c": 80, "grpc": 80, "https": 443, "wss": 443, "h2": 443, "grpcs": 443, "ajp": 8009, "fcgi": 8000}
	return p.Upstream(authority, defaultPort[strings.ToLower(scheme)])
}

var variable = regexp.MustCompile(`\$(\w+|\{\w+\})`)

// Expand replaces $name and ${name} by what value returns, or leaves them. The
// result is limited, as is that of all calls together: variables that contain
// others can grow very fast.
func (p *Proxy) Expand(s string, value func(name string) (string, bool)) string {
	if p.Full() {
		return s
	}
	room := 64 << 10
	return variable.ReplaceAllStringFunc(s, func(v string) string {
		if to, ok := value(strings.Trim(v, "${}")); ok && len(to) <= room {
			if p.expanded += len(to); p.expanded > maxBytes {
				p.size = maxRoutes + 1 // see Full
				return v
			}
			room -= len(to)
			return to
		}
		return v
	})
}

// File is one file of a configuration.
type File struct {
	Path string
	Data []byte
}

// ReadFirst reads the first file that exists. Its error is for the caller to
// return.
func (p *Proxy) ReadFirst(ctx context.Context, paths ...string) (File, error) {
	failure := fs.ErrNotExist
	for _, name := range paths {
		data, err := p.Instance.FS.ReadFile(ctx, name)
		if err == nil {
			if p.bytes += len(data); p.bytes > maxBytes {
				return File{}, host.ErrTooLarge
			}
			return File{name, data}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			failure = err
		}
	}
	return File{}, failure
}

// Include reads the files that a configuration includes, in order. pattern may
// have wildcards in its last element. depth is that of the file including them,
// 0 for the main one. Files that cannot be read are counted, except missing ones
// if optional is set.
func (p *Proxy) Include(ctx context.Context, pattern string, depth int, optional bool) []File {
	if depth >= maxDepth || !path.IsAbs(pattern) {
		p.missing++
		return nil
	}
	pattern = path.Clean(pattern)
	names := []string{pattern}
	if strings.ContainsAny(pattern, "*?[") {
		var err error
		if names, err = p.Instance.FS.Glob(ctx, pattern); err != nil {
			p.fail(err, true) // like a pattern without a match
			return nil
		}
		slices.Sort(names)
	}
	var files []File
	for _, name := range names {
		data, done := p.files[name]
		if !done {
			if len(p.files) >= maxFiles {
				p.missing++
				break
			}
			var err error
			if data, err = p.Instance.FS.ReadFile(ctx, name); err != nil {
				p.fail(err, optional)
				data = nil
			}
			if p.files == nil {
				p.files = map[string][]byte{}
			}
			p.files[name] = data
		}
		if p.bytes += len(data); p.bytes > maxBytes {
			p.missing++
			break
		}
		if data != nil {
			files = append(files, File{name, data})
		}
	}
	return files
}

func (p *Proxy) fail(err error, optional bool) {
	switch {
	case errors.Is(err, fs.ErrPermission):
		p.denied++
	case errors.Is(err, fs.ErrNotExist) && optional:
	default:
		p.missing++
	}
}

// Authority returns the "host:port" of a URL, without credentials. It refuses a
// URL with a "@" further on: when a password holds "/", "?" or "#", what looks
// like the host is the user and the start of that password.
func Authority(s string) (authority string, ok bool) {
	_, rest, ok := strings.Cut(s, "://")
	end := strings.IndexAny(rest, "/?#;")
	if end < 0 {
		end = len(rest)
	}
	if !ok || strings.Contains(rest[end:], "@") {
		return "", false
	}
	return rest[strings.LastIndexByte(rest[:end], '@')+1 : end], true
}
