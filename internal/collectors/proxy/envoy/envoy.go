// Package envoy reads the static routes of the Envoy proxy.
package envoy

import (
	"context"
	"net"
	"slices"
	"strconv"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "envoy", Summary: "Domains and upstreams of the Envoy proxy", Phase: collector.Service}
}

// Collect does not ask the admin API: its /config_dump also has keys and tokens,
// and other paths of it stop the server.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return proxy.Collect(ctx, in, func(ctx context.Context, p *proxy.Proxy) error {
		f, err := p.ReadFirst(ctx, "/etc/envoy/envoy.yaml", "/etc/envoy/envoy.yml", "/etc/envoy/envoy.json")
		if err != nil {
			return err
		}
		var c config
		err = collector.Decode(f.Path, f.Data, &c)
		add(p, c)
		return err
	}, "envoy")
}

type config struct {
	Dynamic map[string]struct{} `yaml:"dynamic_resources"`
	Static  struct {
		Listeners []listener `yaml:"listeners"`
		Clusters  []struct {
			Name       string `yaml:"name"`
			Assignment struct {
				Endpoints []struct {
					Members []struct {
						Endpoint struct {
							Address address `yaml:"address"`
						} `yaml:"endpoint"`
					} `yaml:"lb_endpoints"`
				} `yaml:"endpoints"`
			} `yaml:"load_assignment"`
		} `yaml:"clusters"`
	} `yaml:"static_resources"`
}

type address struct {
	Socket struct {
		Protocol string `yaml:"protocol"`
		Address  string `yaml:"address"`
		Port     int    `yaml:"port_value"`
	} `yaml:"socket_address"`
	Pipe struct {
		Path string `yaml:"path"`
	} `yaml:"pipe"`
}

type listener struct {
	Address address `yaml:"address"`
	Chains  []struct {
		Match struct {
			Names []string `yaml:"server_names"`
		} `yaml:"filter_chain_match"`
		Filters []struct {
			// Of an HTTP connection manager, or of a TCP proxy.
			Config struct {
				destination `yaml:",inline"`
				Rds         *struct{} `yaml:"rds"`
				Routes      struct {
					Hosts []virtualHost `yaml:"virtual_hosts"`
				} `yaml:"route_config"`
			} `yaml:"typed_config"`
		} `yaml:"filters"`
	} `yaml:"filter_chains"`
}

type virtualHost struct {
	Domains []string `yaml:"domains"`
	Routes  []struct {
		Match struct {
			Prefix string `yaml:"prefix"`
			Path   string `yaml:"path"`
		} `yaml:"match"`
		Route *destination `yaml:"route"` // absent for a redirection
	} `yaml:"routes"`
}

// maxServers limits one route: many can lead to the same large cluster.
const maxServers = 200

type destination struct {
	Cluster  string `yaml:"cluster"`
	Weighted struct {
		Clusters []struct {
			Name string `yaml:"name"`
		} `yaml:"clusters"`
	} `yaml:"weighted_clusters"`
}

func add(p *proxy.Proxy, c config) {
	if len(c.Dynamic) > 0 {
		p.Warn("it gets a part of its configuration from another server, so some routes are not known")
	}
	clusters := map[string][]address{}
	for _, cluster := range c.Static.Clusters {
		for _, group := range cluster.Assignment.Endpoints {
			for _, m := range group.Members {
				clusters[cluster.Name] = append(clusters[cluster.Name], m.Endpoint.Address)
			}
		}
	}
	upstreams := func(d destination) []fact.Endpoint {
		found := []fact.Endpoint{}
		names := []string{d.Cluster}
		for _, w := range d.Weighted.Clusters {
			names = append(names, w.Name)
		}
		slices.Sort(names)
		known := false
		for _, name := range slices.Compact(names) {
			for _, a := range clusters[name] {
				if len(found) >= maxServers {
					break
				}
				known = true
				to := a.Pipe.Path
				if to == "" {
					to = net.JoinHostPort(a.Socket.Address, strconv.Itoa(a.Socket.Port))
				}
				if e, ok := p.Upstream(to, 0); ok {
					found = append(found, e)
				}
			}
		}
		if !known {
			p.Unresolved() // named by a header, or found while it runs
		}
		return found
	}

	p.ExpectPorts()
	for _, l := range c.Static.Listeners {
		if l.Address.Socket.Protocol == "UDP" {
			continue
		}
		if l.Address.Socket.Port != 0 {
			p.Listen(strconv.Itoa(l.Address.Socket.Port), 0)
		}
		for _, chain := range l.Chains {
			for _, f := range chain.Filters {
				if f.Config.Rds != nil {
					p.Unresolved()
				}
				if f.Config.Cluster != "" || len(f.Config.Weighted.Clusters) > 0 {
					p.Add(fact.Route{Hosts: hosts(p, chain.Match.Names), Upstreams: upstreams(f.Config.destination)})
				}
				for _, h := range f.Config.Routes.Hosts {
					addHost(p, h, upstreams)
				}
			}
		}
	}
}

func addHost(p *proxy.Proxy, h virtualHost, upstreams func(destination) []fact.Endpoint) {
	names := hosts(p, h.Domains)
	for _, r := range h.Routes {
		if p.Full() {
			return
		}
		route := fact.Route{Hosts: names, Path: r.Match.Prefix + r.Match.Path}
		if r.Route != nil {
			route.Upstreams = upstreams(*r.Route)
		}
		if len(route.Hosts)+len(route.Upstreams) > 0 {
			p.Add(route)
		}
	}
}

// hosts drops the port that a domain can have, and "*", which is any.
func hosts(p *proxy.Proxy, domains []string) (names []string) {
	for _, d := range domains {
		if name, _, err := net.SplitHostPort(d); err == nil {
			d = name
		}
		if d == "*" {
			continue
		}
		if name, ok := p.Host(d); ok {
			names = append(names, name)
		}
	}
	return names
}
