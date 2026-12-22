// Package wireguard finds the WireGuard networks of the machine.
package wireguard

import (
	"context"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "wireguard", Summary: "WireGuard networks, and how many peers they have", Phase: collector.Service}
}

var (
	usual  = regexp.MustCompile(`^wg[\w-]*$`)
	device = regexp.MustCompile(`^[\w.=+-]{1,15}$`)
)

// Collect starts from interfaces that exist: asking about WireGuard on a machine
// that does not use it loads its kernel module. The files in /etc/wireguard hold
// private keys, and are not read.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	units := map[string]string{} // by interface
	for _, f := range in.Known {
		if u, ok := f.(fact.Unit); ok && u.State == "exited" {
			if name, ok := strings.CutPrefix(u.Name, "wg-quick@"); ok {
				units[strings.TrimSuffix(name, ".service")] = u.Name
			}
		}
	}
	peers := map[string]int{}
	for _, f := range in.Known {
		if a, ok := f.(fact.HostAddress); ok && (usual.MatchString(a.Interface) || units[a.Interface] != "") {
			peers[a.Interface] = 0
		}
	}
	if len(peers) == 0 {
		return res, collector.ErrAbsent
	}
	counted := false
	if in.Host.Info().Elevated {
		out, err := in.Host.Run(ctx, host.Command{Args: []string{"wg", "show", "all", "peers"}, Privileged: true})
		if counted = err == nil && out.ExitCode == 0; counted {
			count(string(out.Stdout), peers)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(peers)) {
		vpn := fact.VPN{Tool: "wireguard", Interface: name}
		if units[name] != "" {
			vpn.By = fact.Ref{Kind: fact.RefUnit, ID: units[name]}
		}
		if counted {
			vpn.Peers = strconv.Itoa(peers[name])
		}
		res.Facts = append(res.Facts, vpn)
		if units[name] != "" && counted {
			res.Facts = append(res.Facts, fact.Detail{
				At: fact.Ref{Kind: fact.RefUnit, ID: units[name]}, Name: fact.Peers, Values: []string{strconv.Itoa(peers[name])},
			})
		}
	}
	if !counted {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelInfo, Code: "unresolved_value", Message: "how many peers WireGuard has is not known: it takes the command wg, and --sudo",
		})
	}
	return res, nil
}

// count reads lines of an interface and a public key, which is dropped.
func count(s string, peers map[string]int) {
	for line := range strings.Lines(s) {
		if f := strings.Fields(line); len(f) == 2 && device.MatchString(f[0]) && f[1] != "(none)" {
			peers[f[0]]++
		}
	}
}
