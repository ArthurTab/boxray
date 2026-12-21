package caddy

import (
	"encoding/json"
	"maps"
	"net"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/fact"
)

// config is what a Caddy configuration says about routing. The rest of the
// document, which holds password hashes, tokens and headers, is not decoded.
type config struct {
	routes     []fact.Route // without By and Vantage
	unresolved int          // values with placeholders, dynamic upstreams...
	sockets    int          // Unix sockets
	size       int          // of routes, see maxSize
}

// maxSize limits the hosts and upstreams of all routes together. Nested routes
// repeat the hosts of their parents: without a limit, 100 KB of configuration
// written by a local user could exhaust the memory of the machine.
const maxSize = 20_000

func (c *config) add(r fact.Route) {
	c.size += 1 + len(r.Hosts) + len(r.Upstreams)
	if c.size <= maxSize {
		c.routes = append(c.routes, r)
	}
}

type route struct {
	Match []struct {
		Host []string `json:"host"`
		Path []string `json:"path"`
	} `json:"match"`
	Handle []struct {
		Handler   string `json:"handler"`
		Upstreams []struct {
			Dial string `json:"dial"`
		} `json:"upstreams"`
		DynamicUpstreams *struct{} `json:"dynamic_upstreams"`
		Routes           []route   `json:"routes"`
		HandleResponse   []struct {
			Routes []route `json:"routes"`
		} `json:"handle_response"`
	} `json:"handle"`
}

// parse returns what it understood, even with an error.
func parse(data []byte) (config, error) {
	var doc struct {
		Apps struct {
			HTTP struct {
				Servers map[string]struct {
					Routes []route `json:"routes"`
					Errors struct {
						Routes []route `json:"routes"`
					} `json:"errors"`
				} `json:"servers"`
			} `json:"http"`
		} `json:"apps"`
	}
	// After a value of the wrong type, Unmarshal still decodes the others.
	err := json.Unmarshal(data, &doc)
	var c config
	for _, name := range slices.Sorted(maps.Keys(doc.Apps.HTTP.Servers)) {
		server := doc.Apps.HTTP.Servers[name]
		c.walk(server.Routes, nil, "")
		c.walk(server.Errors.Routes, nil, "")
	}
	return c, err
}

// walk adds a fact.Route per reverse_proxy, with the hosts and path that lead to
// it. Hosts that lead to no proxy, such as a static site, get a fact without
// upstreams, so that the domain is still known.
func (c *config) walk(routes []route, hosts []string, path string) {
	for _, r := range routes {
		if c.size > maxSize {
			return
		}
		hosts, path := hosts, path
		own := false // has hosts of its own
		if len(r.Match) > 0 {
			hosts, own = c.hosts(r, hosts)
		}
		if len(r.Match) == 1 && len(r.Match[0].Path) == 1 {
			path = r.Match[0].Path[0]
		}

		before := len(c.routes)
		for _, h := range r.Handle {
			switch h.Handler {
			case "subroute":
				c.walk(h.Routes, hosts, path)
			case "reverse_proxy":
				upstreams := []fact.Endpoint{}
				for _, u := range h.Upstreams {
					if e, ok := c.upstream(u.Dial); ok {
						upstreams = append(upstreams, e)
					}
				}
				if h.DynamicUpstreams != nil {
					c.unresolved++
				}
				c.add(fact.Route{Hosts: hosts, Path: path, Upstreams: upstreams})
			case "invoke": // a named route, defined elsewhere
				c.unresolved++
			}
			for _, response := range h.HandleResponse {
				c.walk(response.Routes, hosts, path)
			}
		}
		if !own {
			continue
		}
		covered := map[string]bool{}
		for _, r := range c.routes[before:] {
			for _, h := range r.Hosts {
				covered[h] = true
			}
		}
		rest := slices.DeleteFunc(slices.Clone(hosts), func(h string) bool { return covered[h] })
		if len(rest) > 0 {
			c.add(fact.Route{Hosts: rest, Path: path})
		}
	}
}

// hostPattern accepts names, wildcards and IP addresses, in any alphabet. It
// rejects placeholders such as {env.DOMAIN}, and user:password@host.
var hostPattern = regexp.MustCompile(`^[\p{L}\p{N}._*:-]+$`)

// hosts returns the hosts that r matches. Its matcher sets are alternatives, and
// a set without hosts accepts those of the parent. Hosts do not add up: inside
// *.example.com, a.example.com stands alone. None means any host.
func (c *config) hosts(r route, parent []string) (hosts []string, own bool) {
	inherits := false
	for _, m := range r.Match {
		inherits = inherits || len(m.Host) == 0
		for _, h := range m.Host {
			if !hostPattern.MatchString(h) {
				c.unresolved++
				continue
			}
			own = true
			hosts = append(hosts, strings.ToLower(h))
		}
	}
	if inherits {
		hosts = append(hosts, parent...)
	}
	slices.Sort(hosts)
	return slices.Compact(hosts), own
}

// upstream parses a Caddy network address: "host:port", ":port",
// "tcp/host:port" or "unix//run/x.sock".
func (c *config) upstream(dial string) (fact.Endpoint, bool) {
	if network, address, ok := strings.Cut(dial, "/"); ok {
		if strings.HasPrefix(network, "unix") {
			c.sockets++
			return fact.Endpoint{}, false
		}
		if strings.HasPrefix(network, "tcp") {
			dial = address
		}
	}
	host, portText, err := net.SplitHostPort(dial)
	port, err2 := strconv.ParseUint(portText, 10, 16)
	if host == "" {
		host = "localhost"
	}
	if err != nil || err2 != nil || !hostPattern.MatchString(host) {
		c.unresolved++
		return fact.Endpoint{}, false
	}
	return fact.Endpoint{Host: strings.ToLower(host), Port: uint16(port)}, true
}
