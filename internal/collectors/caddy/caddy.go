// Package caddy reads the routes of the Caddy web server.
package caddy

import (
	"context"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

const adminPort = 2019

// programs are Caddy, and FrankenPHP, which is Caddy with PHP inside.
var programs = []string{"caddy", "frankenphp"}

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "caddy", Summary: "Domains and upstreams of the Caddy web server, FrankenPHP included", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return collector.CollectProxies(ctx, in, func(ctx context.Context, p *collector.Proxy) error {
		data, err := read(ctx, in, p)
		if err != nil {
			return err
		}
		return parse(data, p)
	}, programs...)
}

// read returns the running configuration, as JSON, from the admin API or from
// the copy that Caddy saves each time it changes.
//
// `caddy adapt` is not used: it would run a program of the target on its
// configuration, with the environment of boxray instead of that of Caddy.
func read(ctx context.Context, in collector.Input, p *collector.Proxy) ([]byte, error) {
	inst := p.Instance
	// The API inside a container only listens there. The name is that which Caddy
	// expects.
	if inst.Vantage == "" {
		if data, err := p.Get(ctx, adminPort, "localhost", "/config/"); err == nil {
			return data, nil
		}
	}
	paths := []string{"/config/caddy/autosave.json", "/root/.config/caddy/autosave.json"}
	if inst.Ref.Kind != fact.RefContainer {
		home, err := home(ctx, in, inst)
		if err != nil {
			return nil, err
		}
		paths = []string{path.Join(home, ".config/caddy/autosave.json")}
	}
	f, err := p.ReadFirst(ctx, paths...)
	return f.Data, err
}

// home finds the home directory of the user that runs a Caddy of the machine,
// under which it saves its configuration.
//
// ponytail: a custom XDG_CONFIG_HOME is missed. Only the environment of the
// process has it, among secrets.
func home(ctx context.Context, in collector.Input, inst collector.Instance) (string, error) {
	users := map[int]string{}
	for _, f := range in.Known {
		if p, ok := f.(fact.Process); ok {
			users[p.PID] = p.User
		}
	}
	name := users[inst.PID]
	for _, other := range collector.Instances(in, programs...) {
		if other.PID != inst.PID && other.Ref.Kind != fact.RefContainer && users[other.PID] == name {
			return "", fmt.Errorf("several instances share one saved configuration: %w", fs.ErrNotExist)
		}
	}
	data, err := in.Host.ReadFile(ctx, "/etc/passwd")
	if err != nil {
		return "", err
	}
	for line := range strings.Lines(string(data)) {
		// name:password:uid:gid:comment:home:shell
		f := strings.Split(strings.TrimSpace(line), ":")
		if len(f) == 7 && (f[0] == name || f[2] == name) && path.IsAbs(f[5]) {
			return f[5], nil
		}
	}
	return "", fmt.Errorf("unknown user: %w", fs.ErrNotExist)
}
