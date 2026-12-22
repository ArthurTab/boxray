// Package frpc reads what the client of frp publishes through its server, which
// needs no open port here.
package frpc

import (
	"context"
	"errors"
	"net"
	"path"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "frpc", Summary: "Domains and upstreams of the frp client", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return proxy.Collect(ctx, in, func(ctx context.Context, p *proxy.Proxy) error {
		var paths []string
		for _, dir := range []string{"/etc/frp", "/usr/local/frp", "/opt/frp"} {
			for _, ext := range []string{".toml", ".yaml", ".ini"} { // the last, before 0.52
				paths = append(paths, dir+"/frpc"+ext)
			}
		}
		main, err := p.ReadFirst(ctx, paths...)
		if err != nil {
			return err
		}
		return read(ctx, p, main, 0)
	}, "frpc")
}

// config leaves out the token of the server and the keys of proxies.
type config struct {
	Includes []string      `yaml:"includes"`
	Proxies  []proxyConfig `yaml:"proxies"`
}

type proxyConfig struct {
	LocalIP       string    `yaml:"localIP"`
	LocalPort     int       `yaml:"localPort"`
	CustomDomains []string  `yaml:"customDomains"`
	Subdomain     string    `yaml:"subdomain"`
	Plugin        *struct{} `yaml:"plugin"`
}

var errSyntax = errors.New("syntax error")

func read(ctx context.Context, p *proxy.Proxy, f proxy.File, depth int) (err error) {
	var c config
	if path.Ext(f.Path) == ".ini" {
		c = parseINI(string(f.Data))
	} else {
		err = collector.Decode(f.Path, f.Data, &c)
	}
	for _, one := range c.Proxies {
		if p.Full() {
			return err
		}
		add(p, one)
	}
	for _, pattern := range c.Includes {
		if !path.IsAbs(pattern) {
			pattern = path.Join(path.Dir(f.Path), pattern)
		}
		for _, other := range p.Include(ctx, pattern, depth, false) {
			if read(ctx, p, other, depth+1) != nil {
				err = errSyntax
			}
		}
	}
	return err
}

func add(p *proxy.Proxy, one proxyConfig) {
	route := fact.Route{Through: "frp"}
	for _, d := range one.CustomDomains {
		if host, ok := p.Host(d); ok {
			route.Hosts = append(route.Hosts, host)
		}
	}
	if one.Subdomain != "" {
		p.Unresolved() // of a domain that only the server knows
	}
	if one.LocalPort != 0 && one.Plugin == nil {
		if e, ok := p.Upstream(net.JoinHostPort(one.LocalIP, strconv.Itoa(one.LocalPort)), 0); ok {
			route.Upstreams = []fact.Endpoint{e}
		}
	}
	if len(route.Hosts)+len(route.Upstreams) > 0 {
		p.Add(route)
	}
}

// parseINI reads the old format. Each section but [common] is a proxy.
func parseINI(s string) (c config) {
	var now *proxyConfig
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(line, "["); ok {
			now = nil
			if name, _, _ = strings.Cut(name, "]"); name != "common" {
				c.Proxies = append(c.Proxies, proxyConfig{})
				now = &c.Proxies[len(c.Proxies)-1]
			}
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok || line[0] == '#' || line[0] == ';' {
			continue
		}
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if now == nil {
			if key == "includes" {
				c.Includes = strings.Split(strings.ReplaceAll(value, " ", ""), ",")
			}
			continue
		}
		switch key {
		case "local_ip":
			now.LocalIP = value
		case "local_port":
			now.LocalPort, _ = strconv.Atoi(value) // a range is several
		case "custom_domains":
			now.CustomDomains = strings.Split(strings.ReplaceAll(value, " ", ""), ",")
		case "subdomain":
			now.Subdomain = value
		case "plugin":
			now.Plugin = &struct{}{}
		case "role":
			if value == "visitor" {
				*now = proxyConfig{}
			}
		}
	}
	return c
}
