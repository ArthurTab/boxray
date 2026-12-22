// Package ngrok reads what the ngrok agent publishes on the Internet, which needs no
// open port.
package ngrok

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

// The agent takes the first of these ports that is free.
//
// ponytail: another one, set with web_addr, is missed: any other port of the
// agent could be something that it forwards.
const (
	firstPort = 4040
	lastPort  = 4049
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "ngrok", Summary: "Domains and upstreams of the ngrok agent", Phase: collector.Service}
}

// Collect does not read the file of the agent, which holds its token.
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
			data, err := p.Get(ctx, port, "localhost", "/api/tunnels")
			if err != nil {
				continue
			}
			if tunnels, err := parse(data); err == nil {
				add(p, tunnels)
				return nil
			}
		}
		p.Warn("its web interface did not answer, so the domains that it publishes are not known")
		return nil
	}, "ngrok")
}

type tunnel struct {
	PublicURL string `json:"public_url"`
	Config    struct {
		Addr string `json:"addr"`
	} `json:"config"`
}

func parse(data []byte) ([]tunnel, error) {
	var c struct {
		Tunnels *[]tunnel `json:"tunnels"`
	}
	if json.Unmarshal(data, &c) != nil || c.Tunnels == nil {
		return nil, errors.New("not the API of ngrok")
	}
	return *c.Tunnels, nil
}

func add(p *proxy.Proxy, tunnels []tunnel) {
	for _, t := range tunnels {
		if p.Full() {
			return
		}
		route := fact.Route{Through: "ngrok"}
		// The host of a TCP address is shared with other people.
		if strings.HasPrefix(t.PublicURL, "http") {
			public, ok := p.URL(t.PublicURL)
			if !ok {
				continue
			}
			route.Hosts = []string{public.Host}
		}
		var e fact.Endpoint
		var ok bool
		switch addr := t.Config.Addr; {
		case strings.HasPrefix(addr, "file:"):
		case strings.Contains(addr, "://"):
			e, ok = p.URL(addr)
		default:
			e, ok = p.Upstream(addr, 80)
		}
		if ok {
			route.Upstreams = []fact.Endpoint{e}
		}
		if len(route.Hosts)+len(route.Upstreams) > 0 {
			p.Add(route)
		}
	}
}
