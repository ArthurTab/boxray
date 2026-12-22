// Package nginx reads the routes of the nginx web server.
package nginx

import (
	"context"
	"maps"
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
	return collector.Info{Name: "nginx", Summary: "Domains and upstreams of the nginx web server", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return proxy.Collect(ctx, in, read, "nginx", "openresty")
}

// read parses the files themselves. `nginx -T` would print them all, but it
// tests the configuration, which can create or touch log files.
func read(ctx context.Context, p *proxy.Proxy) error {
	paths := []string{"/etc/nginx/nginx.conf", "/usr/local/nginx/conf/nginx.conf", "/usr/local/openresty/nginx/conf/nginx.conf"}
	if p.Instance.Ref.Kind == fact.RefContainer {
		// The images of LinuxServer, such as SWAG, keep theirs with the data.
		paths = append([]string{"/config/nginx/nginx.conf"}, paths...)
	}
	main, err := p.ReadFirst(ctx, paths...)
	if err != nil {
		return err
	}
	p.ExpectPorts()
	c := config{Proxy: p}
	var include func(pattern string, depth int) []directive
	include = func(pattern string, depth int) (all []directive) {
		if !path.IsAbs(pattern) {
			pattern = path.Join(path.Dir(main.Path), pattern)
		}
		for _, f := range p.Include(ctx, pattern, depth, false) {
			ds, ok := parse(f.Data, func(pattern string) []directive { return include(pattern, depth+1) })
			c.bad = c.bad || !ok
			all = append(all, ds...)
		}
		return all
	}
	ds, ok := parse(main.Data, func(pattern string) []directive { return include(pattern, 0) })
	c.bad = c.bad || !ok
	c.walk(ds)
	if c.bad {
		return errSyntax
	}
	return nil
}

type config struct {
	*proxy.Proxy
	bad bool // some file was not understood
}

func (c *config) walk(ds []directive) {
	for _, d := range ds {
		if d.name != "http" && d.name != "stream" {
			continue
		}
		upstreams := map[string][]directive{}
		for _, u := range d.block {
			if u.name == "upstream" && len(u.args) == 1 {
				upstreams[strings.ToLower(u.args[0])] = u.block
			}
		}
		vars := set(c.Proxy, nil, d.block)
		anyone := access{forged: c.believesDocker(d.block)}.within(d.block)
		for _, s := range d.block {
			if c.Full() {
				return
			}
			if s.name != "server" {
				continue
			}
			if addresses, ok := c.listen(s.block, d.name == "http"); ok {
				before := len(c.Routes())
				c.server(s.block, upstreams, vars)
				c.ServedOn(before, proxy.Addresses(addresses, 80))
				c.OpenTo(before, anyone.server(s.block))
			}
		}
	}
}

// believesDocker tells whether nginx is in a container and takes the address of
// visitors from a header. The container runtime can bring anyone with an address that
// it believes.
func (c *config) believesDocker(ds []directive) bool {
	return c.Instance.Ref.Kind == fact.RefContainer && slices.ContainsFunc(ds, func(d directive) bool {
		return d.name == "set_real_ip_from" || c.believesDocker(d.block)
	})
}

// listen records the ports of a server block, and returns its addresses, or false for one that uses
// UDP: routes are about TCP.
func (c *config) listen(ds []directive, isHTTP bool) (addresses []string, ok bool) {
	for _, d := range ds {
		if d.name != "listen" || len(d.args) == 0 {
			continue
		}
		if !isHTTP && slices.Contains(d.args[1:], "udp") {
			c.Unresolved()
			return nil, false
		}
		addresses = append(addresses, d.args[0])
		c.Listen(d.args[0], 80)
	}
	if len(addresses) == 0 && isHTTP {
		addresses = []string{"80"}
		c.Listen("80", 0)
	}
	return addresses, true
}

// server adds the routes of a server block. One without a proxy, such as a
// static site, gives a route without upstreams.
func (c *config) server(ds []directive, upstreams map[string][]directive, vars map[string]string) {
	var hosts []string
	for _, d := range ds {
		if d.name != "server_name" {
			continue
		}
		for _, name := range d.args {
			switch {
			case name == "" || name == "_" || name == "localhost" || name == "localhost-nginx-proxy-manager": // customary for "any"
				continue
			case strings.HasPrefix(name, "."):
				name = name[1:]
				if h, ok := c.Host("*." + name); ok {
					hosts = append(hosts, h)
				}
			case strings.HasPrefix(name, "~"):
				c.Unresolved()
				continue
			}
			if h, ok := c.Host(name); ok {
				hosts = append(hosts, h)
			}
		}
	}
	slices.Sort(hosts)
	hosts = slices.Compact(hosts)
	before := len(c.Routes())
	c.location(ds, hosts, "", upstreams, vars)
	if len(hosts) > 0 && len(c.Routes()) == before {
		c.Add(fact.Route{Hosts: hosts})
	}
}

func (c *config) location(ds []directive, hosts []string, prefix string, upstreams map[string][]directive, vars map[string]string) {
	vars = set(c.Proxy, vars, ds)
	for _, d := range ds {
		if c.Full() {
			return
		}
		switch d.name {
		case "location":
			inner := prefix
			switch {
			case len(d.args) == 1:
				inner = d.args[0]
			case len(d.args) == 2 && (d.args[0] == "=" || d.args[0] == "^~"):
				inner = d.args[1]
			}
			c.location(d.block, hosts, inner, upstreams, vars)
		case "if", "limit_except":
			c.location(d.block, hosts, prefix, upstreams, vars)
		case "proxy_pass", "grpc_pass", "fastcgi_pass", "uwsgi_pass", "scgi_pass":
			if len(d.args) == 1 {
				c.Add(fact.Route{Hosts: hosts, Path: prefix, Upstreams: c.upstreams(d.args[0], upstreams, vars)})
			}
		}
	}
}

// upstreams resolves the argument of proxy_pass and the like: a URL, or an
// address in a stream or for FastCGI, whose host can be an upstream block.
func (c *config) upstreams(target string, blocks map[string][]directive, vars map[string]string) []fact.Endpoint {
	endpoints := []fact.Endpoint{}
	target = expand(c.Proxy, target, vars)
	scheme, rest, isURL := strings.Cut(target, "://")
	if !isURL {
		rest = target
	}
	if strings.HasPrefix(rest, "unix:") {
		if e, ok := c.Upstream(rest, 0); ok {
			endpoints = append(endpoints, e)
		}
		return endpoints
	}
	authority := rest
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		authority = rest[:i]
	}
	block, ok := blocks[strings.ToLower(authority)]
	if !ok {
		var e fact.Endpoint
		if isURL {
			e, ok = c.URL(scheme + "://" + authority)
		} else {
			e, ok = c.Upstream(authority, 0)
		}
		if ok {
			endpoints = append(endpoints, e)
		}
		return endpoints
	}
	for _, d := range block {
		if d.name != "server" || len(d.args) == 0 || slices.Contains(d.args[1:], "down") {
			continue
		}
		if e, ok := c.Upstream(d.args[0], 80); ok {
			endpoints = append(endpoints, e)
		}
	}
	return endpoints
}

// maxVars limits what each nested block copies.
const maxVars = 200

// set returns vars with those that a block sets. Many configurations write
// `set $app web; proxy_pass http://$app:8080;` so that nginx resolves the name
// again. A variable with several values is not kept: which one applies depends on
// the request.
func set(p *proxy.Proxy, vars map[string]string, ds []directive) map[string]string {
	if !slices.ContainsFunc(ds, func(d directive) bool { return d.name == "set" || d.name == "if" }) {
		return vars
	}
	vars = maps.Clone(vars) // nil stays nil
	if vars == nil {
		vars = map[string]string{}
	}
	here := map[string]string{}
	var visit func(ds []directive, conditional bool)
	visit = func(ds []directive, conditional bool) {
		for _, d := range ds {
			switch {
			case d.name == "if":
				visit(d.block, true)
			case d.name == "set" && len(d.args) == 2:
				name := strings.TrimPrefix(d.args[0], "$")
				value := expand(p, d.args[1], vars)
				if old, ok := here[name]; ok && old != value || conditional {
					value = "$" + name // stays unresolved
				}
				if len(vars) < maxVars {
					here[name], vars[name] = value, value
				}
			}
		}
	}
	visit(ds, false)
	return vars
}

// expand replaces the variables that have a known value. Those that hold the
// path of the request end the address.
func expand(p *proxy.Proxy, s string, vars map[string]string) string {
	return p.Expand(s, func(name string) (string, bool) {
		if value, ok := vars[name]; ok {
			return value, true
		}
		switch name {
		case "request_uri", "uri", "document_uri":
			return "/", true
		case "is_args", "args", "query_string":
			return "?", true
		}
		return "", false
	})
}
