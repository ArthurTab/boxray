// Package newt notices the tunnel of Pangolin, whose routes only its server knows.
package newt

import (
	"context"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "newt", Summary: "Tunnel of Pangolin: only whether it runs", Phase: collector.Service}
}

// Collect says that something is missing, rather than let the machine look closed.
// Newt gets its routes over the network and keeps no copy. On the machine of
// Pangolin itself, they are those of its Traefik.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return proxy.Collect(ctx, in, func(_ context.Context, p *proxy.Proxy) error {
		p.Warn("it publishes services through a Pangolin server, which alone knows which ones")
		return nil
	}, "newt")
}
