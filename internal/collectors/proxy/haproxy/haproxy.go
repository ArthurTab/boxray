// Package haproxy reads the routes of the HAProxy load balancer.
package haproxy

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "haproxy", Summary: "Domains and backends of the HAProxy load balancer", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return proxy.Collect(ctx, in, read, "haproxy")
}

func read(ctx context.Context, p *proxy.Proxy) error {
	main, err := p.ReadFirst(ctx, "/etc/haproxy/haproxy.cfg", "/usr/local/etc/haproxy/haproxy.cfg")
	if err != nil {
		return err
	}
	p.ExpectPorts()
	data := main.Data
	// The unit of RHEL also gives this directory to HAProxy.
	for _, f := range p.Include(ctx, path.Join(path.Dir(main.Path), "conf.d/*.cfg"), 0, true) {
		data = append(append(data, '\n'), f.Data...)
	}
	parse(data, p)
	return nil
}

// section is a frontend, a backend, or a listen, which is both.
type section struct {
	name     string
	frontend bool
	acls     map[string]*acl
	uses     []use
	fallback string // default_backend
	servers  []fact.Endpoint
	binds    []string // addresses, "" for one that is not understood
}

// acl gathers the lines that share a name: any of them is enough.
type acl struct {
	hosts []string
	paths []string
}

type use struct {
	backend   string // empty for a redirection
	condition []string
	unless    bool
}

func parse(data []byte, p *proxy.Proxy) {
	var sections []*section
	backends := map[string]*section{}
	var s *section
	defaultBackend := "" // of the defaults section
	inDefaults := false
	for line := range strings.Lines(string(data)) {
		w := split(line)
		if len(w) == 0 {
			continue
		}
		switch w[0] {
		case "global", "defaults", "userlist", "peers", "resolvers", "mailers", "program", "http-errors", "ring", "cache", "crt-store", "log-forward", "fcgi-app", "log-profile", "traces":
			s, inDefaults = nil, w[0] == "defaults"
			if inDefaults {
				defaultBackend = ""
			}
			continue
		case "frontend", "backend", "listen":
			if len(w) < 2 {
				continue
			}
			s = &section{name: w[1], frontend: w[0] != "backend", acls: map[string]*acl{}}
			if s.frontend {
				s.fallback = defaultBackend
			}
			inDefaults = false
			sections = append(sections, s)
			if w[0] != "frontend" {
				backends[s.name] = s
			}
			continue
		}
		if inDefaults && w[0] == "default_backend" && len(w) > 1 {
			defaultBackend = w[1]
		}
		if s == nil {
			continue
		}
		switch w[0] {
		case "bind":
			if len(w) > 1 && s.frontend {
				restricted := slices.Contains(w, "interface")
				for a := range strings.SplitSeq(w[1], ",") {
					p.Listen(address(a), 0)
					if restricted {
						a = ""
					}
					s.binds = append(s.binds, address(a))
				}
			}
		case "acl":
			if len(w) > 2 {
				a := s.acls[w[1]]
				if a == nil {
					a = &acl{}
					s.acls[w[1]] = a
				}
				a.add(w[2:], p)
			}
		case "use_backend":
			if len(w) > 1 {
				u := use{backend: w[1]}
				if len(w) > 3 {
					u.condition, u.unless = w[3:], w[2] == "unless"
				}
				s.uses = append(s.uses, u)
			}
		case "redirect", "http-request":
			if i := slices.Index(w, "if"); i > 0 && (w[0] == "redirect" || w[1] == "redirect") {
				s.uses = append(s.uses, use{condition: w[i+1:]})
			}
		case "default_backend":
			if len(w) > 1 {
				s.fallback = w[1]
			}
		case "server", "server-template":
			i := 2
			if w[0] == "server-template" {
				i = 3 // after the number of servers
			}
			if len(w) > i && !slices.Contains(w[i:], "disabled") {
				if e, ok := p.Upstream(address(w[i]), 0); ok {
					s.servers = append(s.servers, e)
				}
			}
		}
	}

	for _, s := range sections {
		if !s.frontend {
			continue
		}
		s.addRoutes(backends, p)
	}
}

func (s *section) addRoutes(backends map[string]*section, p *proxy.Proxy) {
	before := len(p.Routes())
	defer func() { p.ServedOn(before, proxy.Addresses(s.binds, 0)) }()
	if len(s.servers) > 0 {
		p.Add(fact.Route{Upstreams: s.servers})
	}
	if s.fallback != "" {
		s.uses = append(s.uses, use{backend: s.fallback})
	}
	for _, u := range s.uses {
		if p.Full() {
			return
		}
		if u.backend == "" {
			if hosts, path := s.match(u, p); len(hosts) > 0 {
				p.Add(fact.Route{Hosts: hosts, Path: path})
			}
			continue
		}
		b := backends[u.backend]
		if b == nil {
			p.Unresolved() // %[req.hdr(host),map(...)]
			continue
		}
		hosts, path := s.match(u, p)
		// Cloned: the caller of parse modifies the upstreams of each route.
		p.Add(fact.Route{Hosts: hosts, Path: path, Upstreams: append([]fact.Endpoint{}, b.servers...)})
	}
}

// address removes what HAProxy accepts before a network address.
func address(s string) string {
	for _, prefix := range []string{"ipv4@", "ipv6@", "tcp4@", "tcp6@", "tcp@", "quic4@", "quic6@"} {
		s = strings.TrimPrefix(s, prefix)
	}
	return strings.Replace(s, "unix@", "unix:/", 1)
}

// add reads a test, such as "hdr(host) -i a.example.com b.example.com".
func (a *acl) add(w []string, p *proxy.Proxy) {
	var values []string
	flags, mode := true, ""
	for i := 1; i < len(w); i++ {
		switch {
		case flags && w[i] == "--":
			flags = false
		case flags && (w[i] == "-m" || w[i] == "-f" || w[i] == "-M" || w[i] == "-u"):
			if w[i] == "-m" && i+1 < len(w) && (w[i+1] == "end" || w[i+1] == "dom" || w[i+1] == "str") {
				mode = w[i+1]
			} else {
				// Values in a file, or another way to compare.
				if isHost(w[0]) {
					p.Unresolved()
				}
				return
			}
			i++
		case flags && strings.HasPrefix(w[i], "-"):
		default:
			flags = false
			values = append(values, w[i])
		}
	}
	fetch, _, _ := strings.Cut(strings.ToLower(w[0]), ",")
	switch {
	case !isHost(fetch):
		if fetch == "path_beg" || fetch == "path" || fetch == "path_dir" {
			a.paths = append(a.paths, values...)
		}
		return
	case mode == "end", strings.Contains(fetch, "_end("), strings.HasSuffix(fetch, "_end"):
		for i, v := range values {
			name, subdomains := strings.CutPrefix(v, ".")
			values[i] = "*." + name
			if !subdomains {
				values = append(values, name) // "example.com" ends with itself
			}
		}
	case strings.Contains(fetch, "_beg"), strings.Contains(fetch, "_reg"), strings.Contains(fetch, "_sub"), strings.Contains(fetch, "_dir"), strings.Contains(fetch, "_len"):
		p.Unresolved()
		return
	}
	for _, v := range values {
		v, _, _ = strings.Cut(v, ":") // some tests repeat the port
		if h, ok := p.Host(v); ok {
			a.hosts = append(a.hosts, h)
		}
	}
}

// isHost tells whether a test is about the requested domain, from the Host
// header or from TLS.
func isHost(fetch string) bool {
	fetch, _, _ = strings.Cut(strings.ToLower(fetch), ",")
	return strings.HasSuffix(fetch, "(host)") && strings.Contains(fetch, "hdr") || strings.Contains(fetch, "ssl_sni") ||
		strings.Contains(fetch, "ssl_fc_sni") || strings.HasPrefix(fetch, "base_dom")
}

// match returns the hosts and the path that lead to a backend. nil hosts mean
// any, or a condition about something else.
func (s *section) match(u use, p *proxy.Proxy) (hosts []string, path string) {
	if u.unless {
		return nil, ""
	}
	var paths, all []string
	used := map[*acl]bool{} // repeating a name must not repeat its hosts
	use := func(a *acl) {
		if used[a] {
			return
		}
		used[a] = true
		paths = append(paths, a.paths...)
		switch {
		case len(hosts) == 0:
			hosts = slices.Clone(a.hosts)
		case len(a.hosts) > 0:
			hosts = intersect(hosts, a.hosts)
		}
	}
	for i := 0; i < len(u.condition); i++ {
		w := u.condition[i]
		if w == "or" || w == "||" {
			all, hosts = append(all, hosts...), nil
			clear(used)
			if len(all) > maxHosts {
				break
			}
			continue
		}
		negated := strings.HasPrefix(w, "!")
		w = strings.TrimPrefix(w, "!")
		if w == "" { // "! name"
			i++
			continue
		}
		if w == "{" {
			end := slices.Index(u.condition[i:], "}")
			if end < 0 {
				p.Unresolved()
				break
			}
			var a acl
			if end > 1 {
				a.add(slices.Clone(u.condition[i+1:i+end]), p)
			}
			if !negated {
				use(&a)
			}
			i += end
			continue
		}
		if a := s.acls[w]; a != nil && !negated {
			use(a)
		}
	}
	hosts = append(all, hosts...)
	slices.Sort(hosts)
	slices.Sort(paths)
	if paths = slices.Compact(paths); len(paths) == 1 {
		path = paths[0]
	}
	return slices.Compact(hosts), path
}

// maxHosts limits what one condition gathers by repeating a name.
const maxHosts = 20_000

// intersect returns the hosts that both lists accept, which can have wildcards.
func intersect(a, b []string) (both []string) {
	for _, pair := range [][2][]string{{a, b}, {b, a}} {
		accepted := map[string]bool{}
		for _, h := range pair[1] {
			accepted[h] = true
		}
		for _, h := range pair[0] {
			ok := accepted[h]
			for i := range h {
				ok = ok || h[i] == '.' && accepted["*"+h[i:]]
			}
			if ok {
				both = append(both, h)
			}
		}
	}
	return both
}

// split cuts a line into words, without quotes, escapes and comments.
func split(line string) (words []string) {
	var b strings.Builder
	quote, started := byte(0), false
	flush := func() {
		if started {
			words = append(words, b.String())
			b.Reset()
			started = false
		}
	}
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case c == '\\' && quote != '\'' && i+1 < len(line):
			i++
			b.WriteByte(line[i])
			started = true
		case quote != 0:
			b.WriteByte(c)
		case c == '"' || c == '\'':
			quote, started = c, true
		case c == '#':
			flush()
			return words
		case c == ' ' || c == '\t' || c == '\r' || c == '\n':
			flush()
		default:
			b.WriteByte(c)
			started = true
		}
	}
	flush()
	return words
}
