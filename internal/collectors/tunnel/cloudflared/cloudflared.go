// Package cloudflared reads the routes of Cloudflare Tunnel, which publishes
// services without an open port.
package cloudflared

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

// The metrics server takes the first of these ports that is free.
//
// ponytail: another one, given with --metrics, is missed. Asking each port of the
// process would be wrong: "cloudflared access tcp" forwards what it receives to a
// remote service, such as a database.
const (
	firstPort = 20241
	lastPort  = 20245
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "cloudflared", Summary: "Domains and upstreams of Cloudflare Tunnel", Phase: collector.Service}
}

// Collect asks the metrics server, which knows the routes that are really used.
// Those in config.yml are ignored by a tunnel that is managed from the dashboard,
// and nothing outside the arguments of the process tells which kind it is.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return proxy.Collect(ctx, in, func(ctx context.Context, p *proxy.Proxy) error {
		ports := p.Ports()
		if len(ports) == 0 { // hidden
			ports = []uint16{firstPort}
		}
		for _, port := range ports {
			if port < firstPort || port > lastPort {
				continue
			}
			data, err := p.Get(ctx, port, "localhost", "/config")
			if err != nil {
				continue
			}
			if rules, err := parse(data); err == nil {
				add(p, rules)
				return nil
			}
		}
		p.Warn("its metrics server did not give its routes, so the domains that it publishes are not known")
		return nil
	}, "cloudflared")
}

type rule struct {
	Hostname string `json:"hostname"`
	Service  string `json:"service"`
}

func parse(data []byte) ([]rule, error) {
	var c struct {
		Config *struct {
			Ingress []rule `json:"ingress"`
		} `json:"config"`
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	if c.Config == nil {
		return nil, errors.New("not the configuration of cloudflared")
	}
	return c.Config.Ingress, nil
}

func add(p *proxy.Proxy, rules []rule) {
	for _, r := range rules {
		if p.Full() {
			return
		}
		route := fact.Route{Through: "cloudflare_tunnel"}
		if r.Hostname != "" {
			host, ok := p.Host(r.Hostname)
			if !ok {
				continue
			}
			route.Hosts = []string{host}
		}
		switch {
		case strings.HasPrefix(r.Service, "unix"):
			if e, ok := p.Upstream(r.Service, 0); ok {
				route.Upstreams = []fact.Endpoint{e}
			}
		case strings.Contains(r.Service, "://"):
			if e, ok := p.URL(r.Service); ok {
				route.Upstreams = []fact.Endpoint{e}
			}
		}
		// Others are answers of cloudflared itself, such as http_status:404, the
		// usual last rule.
		if len(route.Hosts)+len(route.Upstreams) > 0 {
			p.Add(route)
		}
	}
}
