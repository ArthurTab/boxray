// Package squid reads where the Squid proxy sends requests, when it is told so.
package squid

import (
	"context"
	"net"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "squid", Summary: "Sites and parent proxies of the Squid proxy", Phase: collector.Service}
}

// Collect often finds nothing to link: the usual Squid lets clients go anywhere.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return proxy.Collect(ctx, in, func(ctx context.Context, p *proxy.Proxy) error {
		main, err := p.ReadFirst(ctx, "/etc/squid/squid.conf", "/etc/squid3/squid.conf")
		if err != nil {
			return err
		}
		p.ExpectPorts()
		var c config
		c.read(ctx, p, main.Data, 0)
		if len(c.upstreams)+len(c.hosts) > 0 {
			p.Add(fact.Route{Hosts: c.hosts, Upstreams: c.upstreams})
		}
		return nil
	}, "squid")
}

type config struct {
	hosts     []string
	upstreams []fact.Endpoint
}

// maxPeers is far above what people have.
const maxPeers = 1000

func (c *config) read(ctx context.Context, p *proxy.Proxy, data []byte, depth int) {
	for line := range strings.Lines(string(data)) {
		line, _, _ = strings.Cut(line, " #")
		w := strings.Fields(line)
		if len(w) < 2 || w[0][0] == '#' {
			continue
		}
		switch w[0] {
		case "include":
			for _, pattern := range w[1:] {
				for _, f := range p.Include(ctx, pattern, depth, false) {
					c.read(ctx, p, f.Data, depth+1)
				}
			}
		case "http_port", "https_port":
			p.Listen(w[1], 0)
			for _, option := range w[2:] {
				// The site that Squid is in front of.
				if name, ok := strings.CutPrefix(option, "defaultsite="); ok && len(c.hosts) < maxPeers {
					if host, _, err := net.SplitHostPort(name); err == nil {
						name = host
					}
					if host, ok := p.Host(name); ok {
						c.hosts = append(c.hosts, host)
					}
				}
			}
		case "cache_peer":
			// cache_peer host parent 8080 0 login=user:password. The options are
			// not read. A sibling only tells what it has.
			if len(w) >= 4 && w[2] == "parent" && len(c.upstreams) < maxPeers {
				if e, ok := p.Upstream(net.JoinHostPort(w[1], w[3]), 0); ok {
					c.upstreams = append(c.upstreams, e)
				}
			}
		}
	}
}
