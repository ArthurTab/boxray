// Package traefik reads the routes of the Traefik proxy, from its API, or from
// its files and the labels of containers.
package traefik

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "traefik", Summary: "Routers and services of the Traefik proxy", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	several := len(collector.Instances(in, "traefik")) > 1
	return proxy.Collect(ctx, in, func(ctx context.Context, p *proxy.Proxy) error {
		// The API knows everything, including files and options of the command
		// line. It is only there if someone enabled it.
		if ok, err := readAPI(ctx, p); ok {
			return err
		}
		return readLabels(ctx, in, p, several)
	}, "traefik")
}

const (
	apiPort = 8080
	perPage = 1000
)

type apiRouter struct {
	Name     string   `json:"name"` // with "@" and the provider
	Provider string   `json:"provider"`
	Rule     string   `json:"rule"`
	Service  string   `json:"service"`
	Status   string   `json:"status"`
	Using    []string `json:"using"` // names of entry points
}

type apiService struct {
	Name         string `json:"name"`
	LoadBalancer *struct {
		Servers []struct {
			URL     string `json:"url"`     // HTTP
			Address string `json:"address"` // TCP
		} `json:"servers"`
	} `json:"loadBalancer"`
}

var errAPI = errors.New("unexpected answer")

// readAPI returns false when there is no API. It does not ask for /api/rawdata,
// which also holds the middlewares, and with them password hashes.
func readAPI(ctx context.Context, p *proxy.Proxy) (ok bool, err error) {
	var entryPoints map[string]string
	truncated := false
	for _, protocol := range []string{"http", "tcp"} {
		var routers []apiRouter
		var services []apiService
		for _, list := range []struct {
			name string
			into any
		}{{"routers", &routers}, {"services", &services}} {
			data, err := p.Get(ctx, apiPort, "localhost", fmt.Sprintf("/api/%s/%s?per_page=%d", protocol, list.name, perPage))
			if err == nil {
				err = json.Unmarshal(data, list.into)
			}
			if err != nil {
				// At first, another program can be the one that answers: that port
				// is also a common entry point.
				return protocol != "http" || list.name != "routers", errAPI
			}
		}
		if len(routers) >= perPage || len(services) >= perPage {
			truncated = true
			p.Warn("only its first routers and services are known")
			routers, services = routers[:min(perPage, len(routers))], services[:min(perPage, len(services))]
		}
		if entryPoints == nil {
			entryPoints = readEntryPoints(ctx, p)
		}
		addAPI(p, routers, services, entryPoints)
	}
	if truncated { // the others could serve the same domains elsewhere
		p.ServedOn(0, nil)
	}
	return true, nil
}

// readEntryPoints returns addresses by name. Without them, routes are still known.
func readEntryPoints(ctx context.Context, p *proxy.Proxy) map[string]string {
	addresses := map[string]string{}
	data, err := p.Get(ctx, apiPort, "localhost", "/api/entrypoints")
	if err != nil {
		return addresses
	}
	var list []struct {
		Name    string `json:"name"`
		Address string `json:"address"` // ":443", or ":443/udp"
	}
	if json.Unmarshal(data, &list) == nil {
		for _, e := range list {
			addresses[e.Name] = strings.TrimSuffix(e.Address, "/tcp")
		}
	}
	return addresses
}

// listens returns where a router answers. An unknown entry point has the address
// "", which makes all of them unknown.
func (r apiRouter) listens(entryPoints map[string]string) []fact.Endpoint {
	var addresses []string
	for _, name := range r.Using {
		addresses = append(addresses, entryPoints[name])
	}
	return proxy.Addresses(addresses, 0)
}

func addAPI(p *proxy.Proxy, routers []apiRouter, services []apiService, entryPoints map[string]string) {
	byName := map[string]apiService{}
	for _, s := range services {
		byName[s.Name] = s
	}
	byDefault := 0
	defer func() {
		if byDefault > 0 {
			p.Inform(fmt.Sprintf("%d routers only answer to the name of a container, as by default, and are left out", byDefault))
		}
	}()
	for _, r := range routers {
		if p.Full() {
			return
		}
		name, _, _ := strings.Cut(r.Name, "@")
		// By default, Traefik routes to every container under its own name. It
		// looks like a site and is none.
		if r.Status == "disabled" {
			continue
		}
		if r.Rule == "Host(`"+name+"`)" {
			byDefault++
			continue
		}
		hosts, path, ok := parseRule(r.Rule, p)
		if !ok {
			continue
		}
		service := r.Service
		if !strings.Contains(service, "@") {
			service += "@" + r.Provider
		}
		if strings.HasSuffix(service, "@internal") { // its dashboard, a redirection
			if len(hosts) > 0 {
				p.Add(fact.Route{Hosts: hosts, Path: path, Listens: r.listens(entryPoints)})
			}
			continue
		}
		route := fact.Route{Hosts: hosts, Path: path, Upstreams: []fact.Endpoint{}, Listens: r.listens(entryPoints)}
		if lb := byName[service].LoadBalancer; lb != nil {
			for _, server := range lb.Servers {
				var e fact.Endpoint
				var ok bool
				if server.URL != "" {
					e, ok = p.URL(server.URL)
				} else {
					e, ok = p.Upstream(server.Address, 0)
				}
				if ok {
					route.Upstreams = append(route.Upstreams, e)
				}
			}
		} else {
			p.Unresolved() // weighted, mirroring, or missing
		}
		p.Add(route)
	}
}

// readLabels reads files of routes and the labels of containers, as Traefik does. What its own
// configuration says is not known: that it ignores containers without
// traefik.enable, for example.
func readLabels(ctx context.Context, in collector.Input, p *proxy.Proxy, several bool) error {
	fromFiles, err := readFiles(ctx, p)
	if err != nil {
		return err
	}
	finish := func(labels lookup) error {
		fromFiles.addRoutes(p, labels)
		if fromFiles.bad {
			return errSyntax
		}
		if len(p.Routes()) == 0 {
			return fs.ErrNotExist
		}
		return nil
	}
	if several {
		p.Warn("several Traefik run without an available API: which one uses the labels of containers is not known")
		if err := finish(func(string) ([]fact.Endpoint, bool) { return nil, false }); !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}

	var containers []fact.Container
	runtime, user := "", ""
	for _, f := range in.Known {
		if c, ok := f.(fact.Container); ok && c.PID != 0 {
			containers = append(containers, c)
			if c.ID == p.Instance.Ref.ID {
				runtime, user = c.Runtime, c.User
			}
		}
	}
	containers = slices.DeleteFunc(containers, func(c fact.Container) bool {
		return runtime != "" && c.Runtime != runtime || c.User != user || strings.EqualFold(c.Labels["traefik.enable"], "false")
	})
	return finish(addLabels(p, containers, &fromFiles))
}

// labelled is what the labels of one container say.
type labelled struct {
	fact.Container
	routers  map[string]map[string]string // by "http/name": "rule" and "service"
	services map[string]string            // by "http/name": the port, or "" for a URL
}

func parseLabels(c fact.Container) labelled {
	l := labelled{c, map[string]map[string]string{}, map[string]string{}}
	for key, value := range c.Labels {
		// traefik.http.routers.NAME.rule
		// traefik.http.services.NAME.loadbalancer.server.port
		w := strings.Split(strings.ToLower(key), ".")
		switch {
		case len(w) == 5 && w[2] == "routers":
			name := w[1] + "/" + w[3]
			if l.routers[name] == nil {
				l.routers[name] = map[string]string{}
			}
			l.routers[name][w[4]] = value
		case len(w) == 7 && w[2] == "services":
			name := w[1] + "/" + w[3]
			if w[6] == "port" {
				l.services[name] = value
			} else if _, ok := l.services[name]; !ok {
				l.services[name] = ""
			}
		}
	}
	return l
}

// addLabels returns the services that the labels define, for routers in files.
func addLabels(p *proxy.Proxy, containers []fact.Container, fromFiles *files) lookup {
	var all []labelled
	services := map[string][]fact.Endpoint{} // all replicas together
	for _, c := range containers {
		l := parseLabels(c)
		all = append(all, l)
		for name, port := range l.services {
			if port == "" { // a URL, whose value is not requested
				p.Unresolved()
				services[name] = slices.Clip(services[name]) // known, without an address
				continue
			}
			if e, ok := endpoint(p, c, port); ok {
				services[name] = append(services[name], e)
			}
		}
	}

	find := func(name string) ([]fact.Endpoint, bool) {
		servers, ok := services[name]
		return slices.Clone(servers), ok
	}

	type router struct {
		rule      string
		upstreams []fact.Endpoint // nil for a service of Traefik itself
	}
	routers := map[string]*router{} // replicas repeat them
	var names []string
	implicit := 0
	for _, l := range all {
		if len(l.routers) > 0 && l.Labels["traefik.enable"] == "" {
			implicit++
		}
		if len(l.routers) == 0 && l.Labels["traefik.enable"] != "" {
			p.Unresolved() // the default rule is in the configuration of Traefik
		}
		for name, labels := range l.routers {
			if labels["rule"] == "" {
				p.Unresolved()
				continue
			}
			r := routers[name]
			if r == nil {
				r = &router{rule: labels["rule"], upstreams: []fact.Endpoint{}}
				routers[name] = r
				names = append(names, name)
			}
			protocol, _, _ := strings.Cut(name, "/")
			var own []string // the services of this container for that protocol
			for service := range l.services {
				if strings.HasPrefix(service, protocol+"/") {
					own = append(own, service)
				}
			}
			service, provider, _ := strings.Cut(strings.ToLower(labels["service"]), "@")
			switch {
			case provider == "internal":
				r.upstreams = nil
			case provider == "file":
				// The original, as names in files keep their case.
				if servers, ok := fromFiles.find(p, protocol, labels["service"], find, 0); ok {
					r.upstreams = servers
				} else {
					p.Unresolved()
				}
			case provider != "" && provider != "docker" && provider != "swarm":
				p.Unresolved()
			case service != "":
				if found, ok := services[protocol+"/"+service]; ok {
					r.upstreams = append([]fact.Endpoint{}, found...)
				} else if e, ok := endpoint(p, l.Container, ""); ok {
					// Its labels say nothing of a port.
					r.upstreams = append(r.upstreams, e)
				}
			case len(own) == 0:
				if e, ok := endpoint(p, l.Container, ""); ok {
					r.upstreams = append(r.upstreams, e)
				}
			case len(own) == 1:
				r.upstreams = append([]fact.Endpoint{}, services[own[0]]...)
			default:
				p.Unresolved() // Traefik ignores such a router
			}
		}
	}
	if implicit > 0 {
		p.Warn(fmt.Sprintf("%d containers have routes but no label traefik.enable: Traefik ignores them if exposedByDefault is off", implicit))
	}
	slices.Sort(names)
	for _, name := range names {
		if hosts, path, ok := parseRule(routers[name].rule, p); ok {
			p.Add(fact.Route{Hosts: hosts, Path: path, Upstreams: slices.Clone(routers[name].upstreams)})
		}
	}
	return find
}

// endpoint returns where Traefik reaches a container. Without a port in its
// labels, that is the lowest one that the image declares.
func endpoint(p *proxy.Proxy, c fact.Container, port string) (e fact.Endpoint, ok bool) {
	if port == "" && len(c.Exposed) > 0 {
		port = fmt.Sprint(slices.Min(c.Exposed))
	}
	network := c.Labels["traefik.docker.network"]
	host := ""
	for _, n := range c.Networks {
		if n.IP != "" && (host == "" || n.Name == network) {
			host = n.IP
		}
	}
	if c.HostNet {
		host = "host.docker.internal"
		if p.Instance.Vantage == "" {
			host = "localhost"
		}
	}
	if host == "" || port == "" {
		p.Unresolved()
		return e, false
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	return p.Upstream(host+":"+port, 0)
}
