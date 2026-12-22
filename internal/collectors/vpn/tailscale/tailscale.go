// Package tailscale finds the tailnet of the machine, and what it publishes there
// with "tailscale serve" or on the Internet with "tailscale funnel".
package tailscale

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"net"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

const device = "tailscale0"

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "tailscale", Summary: "Tailscale network, and what serve and funnel publish", Phase: collector.Service}
}

// Collect does not use `tailscale status`, which lists the other machines and the
// addresses of people, nor the state of the daemon, which holds private keys.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	res, err := proxy.Collect(ctx, in, func(ctx context.Context, p *proxy.Proxy) error {
		if p.Instance.Ref.Kind == fact.RefContainer {
			p.Warn("it runs in a container, where what it publishes cannot be read")
			return nil
		}
		out, err := in.Host.Run(ctx, host.Command{Args: []string{"tailscale", "serve", "status", "--json"}})
		if errors.Is(err, fs.ErrNotExist) || err == nil && out.ExitCode != 0 {
			p.Warn("the tailscale command failed, so what it publishes is not known")
			return nil
		}
		if err != nil {
			return err
		}
		var c config
		if err := json.Unmarshal(out.Stdout, &c); err != nil {
			return errors.New("unexpected output") // the original may quote it
		}
		add(p, c)
		return nil
	}, "tailscaled")
	if errors.Is(err, collector.ErrAbsent) {
		return res, err
	}
	// Even after an error: without this fact, ports would look blocked.
	for _, f := range in.Known {
		// Tailscale puts its own rules before those of other firewalls.
		if a, ok := f.(fact.HostAddress); ok && a.Interface == device {
			res.Facts = append(res.Facts, fact.VPN{
				Tool: "tailscale", Interface: device, Exempt: true, By: daemon(in), Networks: []string{"100.64.0.0/10", "fd7a:115c:a1e0::/48"},
			})
			break
		}
	}
	return res, err
}

// daemon is the Tailscale of the machine itself.
func daemon(in collector.Input) fact.Ref {
	for _, inst := range collector.Instances(in, "tailscaled") {
		if inst.Vantage == "" {
			return inst.Ref
		}
	}
	return fact.Ref{}
}

// config is the part of ipn.ServeConfig that says what goes where. Handlers can
// also hold a text or a path, which are not read.
type config struct {
	served
	AllowFunnel map[string]bool   // by "name:port"
	Services    map[string]served // by "svc:name"
	Foreground  map[string]struct {
		served
		AllowFunnel map[string]bool
	} // by session
}

type served struct {
	TCP map[string]struct{ TCPForward string } // by port
	Web map[string]struct {                    // by "name:port"
		Handlers map[string]struct{ Proxy string } // by path
	}
}

func add(p *proxy.Proxy, c config) {
	addServed(p, c.served, c.AllowFunnel)
	for _, name := range slices.Sorted(maps.Keys(c.Services)) {
		addServed(p, c.Services[name], nil) // never on the Internet
	}
	for _, session := range slices.Sorted(maps.Keys(c.Foreground)) {
		addServed(p, c.Foreground[session].served, c.Foreground[session].AllowFunnel)
	}
}

func addServed(p *proxy.Proxy, s served, funnel map[string]bool) {
	through := func(hostPort string) string {
		if funnel[hostPort] {
			return "tailscale_funnel"
		}
		return "tailscale_serve"
	}
	for _, hostPort := range slices.Sorted(maps.Keys(s.Web)) {
		name, _, err := net.SplitHostPort(hostPort)
		if err != nil {
			p.Unresolved()
			continue
		}
		name, ok := p.Host(name)
		if !ok {
			continue
		}
		handlers := s.Web[hostPort].Handlers
		for _, path := range slices.Sorted(maps.Keys(handlers)) {
			if p.Full() {
				return
			}
			r := fact.Route{Hosts: []string{name}, Path: path, Through: through(hostPort)}
			if to := handlers[path].Proxy; to != "" {
				if e, ok := upstream(p, to); ok {
					r.Upstreams = []fact.Endpoint{e}
				}
			}
			p.Add(r)
		}
	}
	for _, port := range slices.Sorted(maps.Keys(s.TCP)) {
		to := s.TCP[port].TCPForward
		if to == "" {
			continue // served by Web
		}
		e, ok := upstream(p, to)
		if !ok || p.Full() {
			continue
		}
		r := fact.Route{Upstreams: []fact.Endpoint{e}, Through: "tailscale_serve"}
		// Only funnel names the machine here.
		for _, hostPort := range slices.Sorted(maps.Keys(funnel)) {
			name, p2, err := net.SplitHostPort(hostPort)
			if err != nil || p2 != port || !funnel[hostPort] {
				continue
			}
			if name, ok := p.Host(name); ok {
				r.Hosts, r.Through = append(r.Hosts, name), "tailscale_funnel"
			}
		}
		p.Add(r)
	}
}

// upstream parses "http://localhost:3000/", "https+insecure://localhost:8443",
// "localhost:3030" and "3030".
func upstream(p *proxy.Proxy, s string) (fact.Endpoint, bool) {
	if _, err := strconv.ParseUint(s, 10, 16); err == nil {
		return p.Upstream(":"+s, 0)
	}
	if strings.HasPrefix(s, "unix:") || !strings.Contains(s, "://") {
		return p.Upstream(s, 80)
	}
	if rest, ok := strings.CutPrefix(s, "https+insecure://"); ok {
		s = "https://" + rest
	}
	return p.URL(s)
}
