package caddy

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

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

// parse fills p with what it understood, even when it returns an error. Only
// routing is decoded: the rest of the document holds password hashes, tokens and
// headers.
func parse(data []byte, p *collector.Proxy) error {
	var doc struct {
		Apps struct {
			HTTP struct {
				Servers map[string]struct {
					Listen []string `json:"listen"`
					Routes []route  `json:"routes"`
					Errors struct {
						Routes []route `json:"routes"`
					} `json:"errors"`
				} `json:"servers"`
			} `json:"http"`
		} `json:"apps"`
	}
	// After a value of the wrong type, Unmarshal still decodes the others.
	err := json.Unmarshal(data, &doc)
	c := config{p}
	for _, name := range slices.Sorted(maps.Keys(doc.Apps.HTTP.Servers)) {
		server := doc.Apps.HTTP.Servers[name]
		before := len(c.Routes())
		c.walk(server.Routes, nil, "")
		c.walk(server.Errors.Routes, nil, "")
		for i, address := range server.Listen { // "tcp/host:port"
			if network, rest, ok := strings.Cut(address, "/"); ok && (network == "tcp" || network == "tcp4" || network == "tcp6") {
				server.Listen[i] = rest
			}
		}
		c.ServedOn(before, collector.Addresses(server.Listen, 0))
	}
	return err
}

type config struct{ *collector.Proxy }

// walk adds a fact.Route per reverse_proxy, with the hosts and path that lead to
// it. Hosts that lead to no proxy, such as a static site, get a fact without
// upstreams, so that the domain is still known.
func (c *config) walk(routes []route, hosts []string, path string) {
	for _, r := range routes {
		if c.Full() {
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

		before := len(c.Routes())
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
					c.Unresolved()
				}
				c.Add(fact.Route{Hosts: hosts, Path: path, Upstreams: upstreams})
			case "invoke": // a named route, defined elsewhere
				c.Unresolved()
			}
			for _, response := range h.HandleResponse {
				c.walk(response.Routes, hosts, path)
			}
		}
		if !own {
			continue
		}
		covered := map[string]bool{}
		for _, r := range c.Routes()[before:] {
			for _, h := range r.Hosts {
				covered[h] = true
			}
		}
		rest := slices.DeleteFunc(slices.Clone(hosts), func(h string) bool { return covered[h] })
		if len(rest) > 0 {
			c.Add(fact.Route{Hosts: rest, Path: path})
		}
	}
}

// hosts returns the hosts that r matches. Its matcher sets are alternatives, and
// a set without hosts accepts those of the parent. Hosts do not add up: inside
// *.example.com, a.example.com stands alone. None means any host.
func (c *config) hosts(r route, parent []string) (hosts []string, own bool) {
	inherits := false
	for _, m := range r.Match {
		inherits = inherits || len(m.Host) == 0
		for _, h := range m.Host {
			if h, ok := c.Host(h); ok {
				own = true
				hosts = append(hosts, h)
			}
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
	if network, address, ok := strings.Cut(dial, "/"); ok && strings.HasPrefix(network, "tcp") {
		dial = address
	}
	return c.Upstream(dial, 0)
}
