package caddy

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type route struct {
	Group    string    `json:"group"`
	Terminal bool      `json:"terminal"`
	Match    []matcher `json:"match"`
	Handle   []handler `json:"handle"`
}

type handler struct {
	Handler    string          `json:"handler"`
	StatusCode json.RawMessage `json:"status_code"`
	Abort      bool            `json:"abort"`
	Upstreams  []struct {
		Dial string `json:"dial"`
	} `json:"upstreams"`
	DynamicUpstreams *struct{} `json:"dynamic_upstreams"`
	Routes           []route   `json:"routes"`
	HandleResponse   []struct {
		Routes []route `json:"routes"`
	} `json:"handle_response"`
}

// parse fills p with what it understood, even when it returns an error. Only
// routing is decoded: the rest of the document holds password hashes, tokens and
// headers.
func parse(data []byte, p *collector.Proxy) error {
	var doc struct {
		Apps struct {
			HTTP struct {
				Servers map[string]struct {
					Listen         []string        `json:"listen"`
					Routes         []route         `json:"routes"`
					TrustedProxies json.RawMessage `json:"trusted_proxies"`
					Errors         struct {
						Routes []route `json:"routes"`
					} `json:"errors"`
				} `json:"servers"`
			} `json:"http"`
		} `json:"apps"`
	}
	// After a value of the wrong type, Unmarshal still decodes the others.
	err := json.Unmarshal(data, &doc)
	c := config{Proxy: p}
	work := 0
	for _, name := range slices.Sorted(maps.Keys(doc.Apps.HTTP.Servers)) {
		server := doc.Apps.HTTP.Servers[name]
		before := len(c.Routes())
		c.audience = audience{work: &work, gets: map[string][]string{}, falls: map[string]bool{}, forged: !believed(p, server.TrustedProxies)}
		c.walk(server.Routes, nil, "", nil)
		// Those who are allowed in get error pages too, but this gives them nothing new.
		var from []string
		if !c.refusesWithPage {
			from = []string{}
		}
		c.walk(server.Errors.Routes, nil, "", from)
		c.apply(c.Routes()[before:])
		for i, address := range server.Listen { // "tcp/host:port"
			if network, rest, ok := strings.Cut(address, "/"); ok && (network == "tcp" || network == "tcp4" || network == "tcp6") {
				server.Listen[i] = rest
			}
		}
		c.ServedOn(before, collector.Addresses(server.Listen, 0))
	}
	if err == nil && c.wrong {
		err = errors.New("a matcher is not as expected")
	}
	return err
}

type config struct {
	*collector.Proxy
	audience
	wrong bool // a matcher was not understood
}

// walk adds a fact.Route per reverse_proxy, with the hosts and path that lead to
// it. Hosts that lead to no proxy, such as a static site, get a fact without
// upstreams, so that the domain is still known. from is who gets there, as in
// fact.Route.From.
func (c *config) walk(routes []route, hosts []string, path string, from []string) {
	groups := map[string]bool{}
	for _, r := range routes {
		if c.Full() {
			return
		}
		if slices.ContainsFunc(r.Match, func(m matcher) bool { return m.wrong }) {
			c.wrong = true
		}
		for i, m := range r.Match {
			if m.header && c.forged {
				r.Match[i].from, r.Match[i].except = nil, nil
			}
		}
		parent, hosts, path := hosts, hosts, path
		own := false // has hosts of its own
		if len(r.Match) > 0 {
			hosts, own = c.hosts(r, hosts)
		}
		if len(r.Match) == 1 && len(r.Match[0].Path) == 1 {
			path = r.Match[0].Path[0]
		}

		if len(parent) == 0 && own && !r.Terminal {
			for _, h := range hosts {
				c.falls[h] = true
			}
		}

		before := len(c.Routes())
		inside := within(r.Match, from)
		for _, h := range r.Handle {
			switch h.Handler {
			case "subroute":
				c.walk(h.Routes, hosts, path, inside)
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
				c.give(hosts, inside)
			case "invoke": // a named route, defined elsewhere
				c.Unresolved()
			case "static_response":
				if !h.refuses() {
					c.give(hosts, inside)
				}
			case "error":
				c.refusesWithPage = true
			default:
				if !slices.Contains(helpers, h.Handler) {
					c.give(hosts, inside)
				}
			}
			for _, response := range h.HandleResponse {
				c.walk(response.Routes, hosts, path, inside)
			}
		}
		// Only the first route of a group that matches applies, so another one can come
		// instead of the guard.
		if guard := r.guard(); guard != nil && !groups[r.Group] && (from == nil || len(from) > 0) {
			from = guard
		}
		if r.Group != "" {
			groups[r.Group] = true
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
