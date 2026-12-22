package traefik

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

// static is the part of the main configuration that says where the routes are.
type static struct {
	Providers struct {
		File *struct {
			Directory string `yaml:"directory"`
			Filename  string `yaml:"filename"`
		} `yaml:"file"`
		HTTP *struct{} `yaml:"http"`
	} `yaml:"providers"`
}

// dynamic is a file of routes. The middlewares, which hold password hashes, are
// not decoded.
type dynamic struct {
	HTTP protocol `yaml:"http"`
	TCP  protocol `yaml:"tcp"`
}

type protocol struct {
	Routers map[string]struct {
		Rule    string `yaml:"rule"`
		Service string `yaml:"service"`
	} `yaml:"routers"`
	Services map[string]service `yaml:"services"`
}

type service struct {
	LoadBalancer *struct {
		Servers []struct {
			URL     string `yaml:"url"`     // HTTP
			Address string `yaml:"address"` // TCP
		} `yaml:"servers"`
	} `yaml:"loadBalancer"`
	Weighted *struct {
		Services []struct {
			Name string `yaml:"name"`
		} `yaml:"services"`
	} `yaml:"weighted"`
	Mirroring *struct {
		Service string `yaml:"service"`
	} `yaml:"mirroring"`
	Failover *struct {
		Service  string `yaml:"service"`
		Fallback string `yaml:"fallback"`
	} `yaml:"failover"`
}

var errSyntax = errors.New("syntax error")

// files are the routes and services that the files of one Traefik define.
type files struct {
	protocols map[string]protocol // "http" and "tcp"
	bad       bool                // some file was not understood
	visits    int                 // of services, by find
}

// readFiles finds the files of routes, from the main configuration. When that is
// in the arguments of the program, which boxray never asks for, it looks where
// people and platforms put them.
func readFiles(ctx context.Context, p *proxy.Proxy) (f files, err error) {
	f.protocols = map[string]protocol{"http": {}, "tcp": {}}
	main, err := p.ReadFirst(ctx, "/etc/traefik/traefik.yml", "/etc/traefik/traefik.yaml", "/etc/traefik/traefik.toml")
	switch {
	case ctx.Err() != nil:
		return f, ctx.Err()
	case errors.Is(err, fs.ErrPermission):
		p.Warn("its API is not available and its configuration is not readable, so routes defined in files are not known")
		return f, nil
	case err != nil:
		// Those of Coolify are in /traefik/dynamic.
		for _, dir := range []string{"/etc/traefik", "/traefik/dynamic", "/dynamic"} {
			f.readDir(ctx, p, dir, 1, true)
		}
		return f, ctx.Err()
	}
	var s static
	if collector.Decode(main.Path, main.Data, &s) != nil {
		f.bad = true
	}
	if s.Providers.HTTP != nil {
		p.Warn("its API is not available, so the routes that it gets from another program over HTTP are not known")
	}
	if s.Providers.File != nil {
		if name := s.Providers.File.Filename; name != "" {
			f.read(ctx, p, name)
		}
		if dir := s.Providers.File.Directory; dir != "" {
			f.readDir(ctx, p, dir, 3, false)
		}
	}
	return f, ctx.Err()
}

// readDir reads the files of a directory and, as Traefik does, of those inside.
func (f *files) readDir(ctx context.Context, p *proxy.Proxy, dir string, depth int, guessed bool) {
	names, err := p.Instance.FS.Glob(ctx, path.Join(dir, "*"))
	if err != nil {
		if !guessed || errors.Is(err, fs.ErrPermission) {
			p.Warn("a directory of its routes could not be read")
		}
		return
	}
	for _, name := range names {
		switch path.Ext(name) {
		case ".yml", ".yaml", ".toml":
			if base := path.Base(name); guessed && strings.TrimSuffix(base, path.Ext(base)) == "traefik" {
				continue
			}
			f.read(ctx, p, name)
		case "":
			// Without an extension, probably a directory.
			if depth > 0 && ctx.Err() == nil {
				f.readDir(ctx, p, name, depth-1, true)
			}
		}
	}
}

func (f *files) read(ctx context.Context, p *proxy.Proxy, name string) {
	for _, file := range p.Include(ctx, name, 0, false) {
		var d dynamic
		if collector.Decode(file.Path, file.Data, &d) != nil {
			// Traefik runs these files as templates first.
			if strings.Contains(string(file.Data), "{{") {
				p.Unresolved()
			} else {
				f.bad = true
			}
		}
		for name, from := range map[string]protocol{"http": d.HTTP, "tcp": d.TCP} {
			to := f.protocols[name]
			if to.Routers == nil {
				to.Routers = from.Routers
			} else {
				maps.Copy(to.Routers, from.Routers)
			}
			if to.Services == nil {
				to.Services = from.Services
			} else {
				maps.Copy(to.Services, from.Services)
			}
			f.protocols[name] = to
		}
	}
}

// lookup finds the servers of a service by "protocol/name". ok is false when no
// provider that boxray reads defines it.
type lookup func(name string) (servers []fact.Endpoint, ok bool)

// find returns the servers of a service that is defined in a file. labels finds
// those of containers.
func (f *files) find(p *proxy.Proxy, protocol, name string, labels lookup, depth int) (servers []fact.Endpoint, ok bool) {
	name, provider, _ := strings.Cut(name, "@")
	if provider == "docker" || provider == "swarm" {
		return labels(protocol + "/" + strings.ToLower(name))
	}
	s, ok := f.protocols[protocol].Services[name]
	f.visits++
	if !ok || provider != "" && provider != "file" || depth > 5 || f.visits > maxVisits {
		return nil, false
	}
	servers = []fact.Endpoint{}
	add := func(name string) {
		if name == "" || p.Full() || len(servers) > maxServers || f.visits > maxVisits {
			return
		}
		more, ok := f.find(p, protocol, name, labels, depth+1)
		if !ok {
			p.Unresolved()
		}
		servers = append(servers, more...)
	}
	switch {
	case s.LoadBalancer != nil:
		for _, server := range s.LoadBalancer.Servers {
			var e fact.Endpoint
			var ok bool
			if server.URL != "" {
				e, ok = p.URL(server.URL)
			} else {
				e, ok = p.Upstream(server.Address, 0)
			}
			if ok {
				servers = append(servers, e)
			}
		}
	case s.Weighted != nil:
		for _, other := range s.Weighted.Services {
			add(other.Name)
		}
	case s.Mirroring != nil: // its copies get no answer to a visitor
		add(s.Mirroring.Service)
	case s.Failover != nil:
		add(s.Failover.Service)
		add(s.Failover.Fallback)
	default:
		p.Unresolved()
	}
	return servers, true
}

// maxServers limits one service: weighted ones can list each other many times.
const maxServers = 200

// maxVisits limits all of them: a list of services without servers never fills up.
const maxVisits = 20000

func (f *files) addRoutes(p *proxy.Proxy, labels lookup) {
	for _, protocol := range []string{"http", "tcp"} {
		routers := f.protocols[protocol].Routers
		for _, name := range slices.Sorted(maps.Keys(routers)) {
			if p.Full() {
				return
			}
			r := routers[name]
			hosts, path, ok := parseRule(r.Rule, p)
			if !ok {
				continue
			}
			route := fact.Route{Hosts: hosts, Path: path}
			if !strings.HasSuffix(r.Service, "@internal") {
				if route.Upstreams, ok = f.find(p, protocol, r.Service, labels, 0); !ok {
					p.Unresolved()
					route.Upstreams = []fact.Endpoint{}
				}
			}
			if len(route.Hosts)+len(route.Upstreams) > 0 {
				p.Add(route)
			}
		}
	}
}
