// Package apache reads the routes of the Apache web server.
package apache

import (
	"context"
	"errors"
	"net/netip"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

var errSyntax = errors.New("syntax error")

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "apache", Summary: "Virtual hosts and upstreams of the Apache web server", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return proxy.Collect(ctx, in, read, "apache2", "httpd", "httpd-prefork", "httpd-worker", "httpd-event") // Debian, others, SUSE
}

// read parses the files themselves: `apachectl -S` runs a shell script and loads
// every module.
func read(ctx context.Context, p *proxy.Proxy) error {
	main, err := p.ReadFirst(ctx,
		"/etc/apache2/apache2.conf",          // Debian
		"/etc/httpd/conf/httpd.conf",         // RHEL
		"/usr/local/apache2/conf/httpd.conf", // official image
		"/etc/apache2/httpd.conf",            // Alpine, SUSE
	)
	if err != nil {
		return err
	}
	root := path.Dir(main.Path)
	if path.Base(root) == "conf" {
		root = path.Dir(root)
	}
	p.ExpectPorts()
	c := config{Proxy: p, ctx: ctx, root: root, vars: map[string]string{}, balancers: map[string][]string{}}
	c.parse(main.Data, 0)
	c.finish()
	if c.bad {
		return errSyntax
	}
	return nil
}

type config struct {
	*proxy.Proxy
	ctx       context.Context
	root      string            // ServerRoot
	vars      map[string]string // from Define; those of envvars are not known
	balancers map[string][]string
	listens   []string // the addresses of Listen
	main      vhost    // outside any <VirtualHost>
	vhosts    []*vhost
	bad       bool

	// The enclosing sections, which can span files.
	sections []section
}

type section struct {
	name string // lowercase
	arg  string
	skip bool // a condition that does not hold, here or above
}

type vhost struct {
	address string // of <VirtualHost>: several are separated by spaces
	hosts   []string
	routes  []route
}

type route struct {
	path   string
	target string
}

func (c *config) parse(data []byte, depth int) {
	opened := len(c.sections)
	text := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\\\n", " ")
	for line := range strings.Lines(text) {
		if c.Full() {
			break
		}
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		if strings.HasPrefix(line, "</") {
			name := strings.ToLower(strings.Trim(line, "</> \t"))
			if n := len(c.sections); n > opened && c.sections[n-1].name == name {
				c.sections = c.sections[:n-1]
			} else {
				c.bad = true
			}
			continue
		}
		if line[0] == '<' {
			c.open(strings.TrimSuffix(line[1:], ">"))
			continue
		}
		if !c.skipping() {
			if args := split(c.expand(line)); len(args) > 1 {
				c.directive(strings.ToLower(args[0]), args[1:], depth)
			}
		}
	}
	if len(c.sections) > opened { // each file must close what it opens
		c.sections = c.sections[:opened]
		c.bad = true
	}
}

func (c *config) skipping() bool {
	return len(c.sections) > 0 && c.sections[len(c.sections)-1].skip
}

// maxNesting keeps inside fast.
const maxNesting = 100

func (c *config) open(line string) {
	if len(c.sections) >= maxNesting {
		c.bad = true
		return
	}
	name, arg := strings.TrimSpace(line), ""
	if i := strings.IndexAny(name, " \t"); i > 0 {
		name, arg = name[:i], name[i:]
	}
	s := section{name: strings.ToLower(name), arg: strings.TrimSpace(c.expand(arg)), skip: c.skipping()}
	switch negated := strings.HasPrefix(s.arg, "!"); s.name {
	case "ifmodule":
		// Which modules are loaded is not checked: sections for a missing one
		// are rare, those for a loaded one are everywhere.
		s.skip = s.skip || negated
	case "ifdefine":
		_, defined := c.vars[strings.TrimPrefix(s.arg, "!")]
		s.skip = s.skip || defined == negated
	case "virtualhost":
		if !s.skip {
			c.vhosts = append(c.vhosts, &vhost{address: s.arg})
		}
	}
	c.sections = append(c.sections, s)
}

// inside returns the argument of the innermost section of that name.
func (c *config) inside(name string) (arg string, ok bool) {
	for _, s := range slices.Backward(c.sections) {
		if s.name == name {
			return s.arg, true
		}
	}
	return "", false
}

func (c *config) current() *vhost {
	if _, ok := c.inside("virtualhost"); ok {
		return c.vhosts[len(c.vhosts)-1]
	}
	return &c.main
}

// directive needs at least one argument.
func (c *config) directive(name string, args []string, depth int) {
	location := ""
	if arg, ok := c.inside("location"); ok && !strings.HasPrefix(arg, "~") {
		location = strings.Trim(arg, `"`)
	}
	_, isPattern := c.inside("locationmatch")

	switch name {
	case "include", "includeoptional":
		pattern := args[0]
		if !path.IsAbs(pattern) {
			pattern = path.Join(c.root, pattern)
		}
		if strings.HasSuffix(args[0], "/") { // a directory
			pattern = path.Join(pattern, "*")
		}
		for _, f := range c.Include(c.ctx, pattern, depth, name == "includeoptional") {
			c.parse(f.Data, depth+1)
		}
	case "listen":
		c.Listen(args[0], 0)
		c.listens = append(c.listens, args[0])
	case "serverroot":
		if path.IsAbs(args[0]) {
			c.root = args[0]
		}
	case "define":
		c.vars[args[0]] = strings.Join(args[1:], " ")
	case "undefine":
		delete(c.vars, args[0])
	case "servername", "serveralias":
		v := c.current()
		for _, host := range args {
			if _, rest, ok := strings.Cut(host, "://"); ok {
				host = rest
			}
			if name == "servername" {
				host, _, _ = strings.Cut(host, ":")
			}
			if h, ok := c.Host(host); ok && h != "localhost" {
				v.hosts = append(v.hosts, h)
			}
		}
	case "proxypass", "proxypassmatch":
		// ProxyPass [path] url [key=value...]
		if location == "" && !isPattern {
			if len(args) < 2 {
				return
			}
			if name == "proxypass" {
				location = args[0]
			}
			args = args[1:]
		}
		c.proxy(location, args[0])
	case "rewriterule":
		if len(args) == 3 && slices.ContainsFunc(strings.Split(strings.Trim(args[2], "[]"), ","), func(flag string) bool {
			return strings.EqualFold(flag, "P") || strings.EqualFold(flag, "proxy")
		}) {
			c.proxy("", args[1])
		}
	case "sethandler":
		if target, ok := strings.CutPrefix(args[0], "proxy:"); ok {
			c.proxy(location, target)
		}
	case "balancermember":
		balancer, ok := c.inside("proxy")
		if !ok { // BalancerMember balancer://name url
			balancer, args = args[0], args[1:]
		}
		if len(args) > 0 {
			key := balancerName(balancer)
			c.balancers[key] = append(c.balancers[key], args[0])
		}
	}
}

func (c *config) proxy(path, target string) {
	if target != "!" { // an exception to another ProxyPass
		v := c.current()
		v.routes = append(v.routes, route{path, target})
	}
}

// finish adds the routes, once all balancers are known.
func (c *config) finish() {
	listens := proxy.Addresses(c.listens, 0)
	for _, v := range c.vhosts {
		slices.Sort(v.hosts)
		v.hosts = slices.Compact(v.hosts)
		// Those of the main server apply to every virtual host.
		routes := slices.Concat(v.routes, c.main.routes)
		before := len(c.Routes())
		for _, r := range routes {
			if c.Full() {
				return
			}
			c.Add(fact.Route{Hosts: v.hosts, Path: r.path, Upstreams: c.upstreams(r.target)})
		}
		if len(routes) == 0 && len(v.hosts) > 0 {
			c.Add(fact.Route{Hosts: v.hosts})
		}
		c.ServedOn(before, c.addresses(v.address, listens))
	}
	// With virtual hosts, the name of the main server is that of the machine, by
	// custom.
	if len(c.vhosts) == 0 {
		for _, r := range c.main.routes {
			if c.Full() {
				return
			}
			c.Add(fact.Route{Hosts: c.main.hosts, Path: r.path, Upstreams: c.upstreams(r.target)})
		}
		c.ServedOn(0, listens)
	}
}

// addresses returns where a virtual host answers: on its own address, or on those
// of Listen that have its port. nil when it is not sure.
func (c *config) addresses(address string, listens []fact.Endpoint) (found []fact.Endpoint) {
	if len(listens) == 0 {
		return nil
	}
	for a := range strings.FieldsSeq(address) {
		name, port := strings.TrimSuffix(a, ":*"), ""
		if i := strings.LastIndexByte(name, ':'); i >= 0 && !strings.HasSuffix(name, "]") {
			name, port = name[:i], name[i+1:]
		}
		before := len(found)
		for _, l := range listens {
			if port != "" && port != strconv.Itoa(int(l.Port)) {
				continue
			}
			if name != "*" && !strings.EqualFold(name, "_default_") {
				ip, err := netip.ParseAddr(strings.Trim(name, "[]"))
				if err != nil {
					return nil
				}
				l.Host = ip.String()
			}
			if !slices.Contains(found, l) {
				found = append(found, l)
			}
		}
		if len(found) == before || len(found) > len(listens)*4 {
			return nil
		}
	}
	return found
}

// authority matches the part of a URL that says where it goes. What follows can
// hold references to a pattern, such as $1, which are not valid in a URL.
var authority = regexp.MustCompile(`^[a-z0-9]+://[^/?#]*`)

func (c *config) upstreams(target string) []fact.Endpoint {
	endpoints := []fact.Endpoint{}
	members := []string{target}
	if strings.HasPrefix(strings.ToLower(target), "balancer://") {
		members = c.balancers[balancerName(target)]
		if len(members) == 0 {
			c.Unresolved()
		}
	}
	for _, m := range members {
		if strings.HasPrefix(m, "unix:") {
			m, _, _ = strings.Cut(m, "|") // "unix:/run/php.sock|fcgi://localhost"
			if e, ok := c.Upstream(m, 0); ok {
				endpoints = append(endpoints, e)
			}
			continue
		}
		if a := authority.FindString(strings.ToLower(m)); a != "" {
			m = a
		}
		if e, ok := c.URL(m); ok {
			endpoints = append(endpoints, e)
		}
	}
	return endpoints
}

func balancerName(s string) string {
	s = strings.TrimPrefix(strings.ToLower(strings.Trim(s, `"`)), "balancer://")
	s, _, _ = strings.Cut(s, "/")
	return s
}

// expand replaces ${NAME}. Unknown ones, such as those that the environment sets,
// stay as they are, and so does $1.
func (c *config) expand(s string) string {
	if !strings.Contains(s, "${") {
		return s
	}
	return c.Expand(s, func(name string) (string, bool) {
		value, ok := c.vars[name]
		return value, ok
	})
}

// split cuts a line into words, which can be quoted.
func split(line string) (words []string) {
	for line = strings.TrimSpace(line); line != ""; line = strings.TrimSpace(line) {
		if q := line[0]; q == '"' || q == '\'' {
			if word, rest, ok := strings.Cut(line[1:], string(q)); ok {
				words, line = append(words, word), rest
				continue
			}
		}
		i := strings.IndexAny(line, " \t")
		if i < 0 {
			i = len(line)
		}
		words, line = append(words, line[:i]), line[i:]
	}
	return words
}
