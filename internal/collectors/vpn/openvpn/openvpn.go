// Package openvpn finds the OpenVPN networks of the machine.
package openvpn

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io/fs"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "openvpn", Summary: "OpenVPN networks", Phase: collector.Service}
}

// directories hold NAME.conf, by the unit that systemd starts for it.
var directories = map[string]string{
	"openvpn-server": "/etc/openvpn/server/",
	"openvpn-client": "/etc/openvpn/client/",
	"openvpn":        "/etc/openvpn/",
}

var (
	safeName = regexp.MustCompile(`^\w[\w.-]*$`)
	numbered = regexp.MustCompile(`^(tun|tap)\d+$`)
	device   = regexp.MustCompile(`^[\w.=+-]{1,15}$`)
)

// opensFirewall is the unit of a common installation script. It accepts everything from
// the VPN, before the rules of the firewall.
const opensFirewall = "iptables-openvpn.service"

// Collect does not count who is connected: the status file names people.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	instances := collector.Instances(in, "openvpn")
	if len(instances) == 0 {
		return res, collector.ErrAbsent
	}
	diagnose := func(level collector.Level, code, message string) {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{Level: level, Code: code, Message: message})
	}

	addresses := map[string][]netip.Addr{} // by interface
	exempt := false
	for _, f := range in.Known {
		switch f := f.(type) {
		case fact.HostAddress:
			if a, err := netip.ParseAddr(f.IP); err == nil {
				addresses[f.Interface] = append(addresses[f.Interface], a)
			}
		case fact.Unit:
			exempt = exempt || f.Name == opensFirewall && f.State == "exited"
		}
	}

	type running struct {
		config
		ref    fact.Ref
		denied bool
	}
	var found []running
	for _, inst := range instances {
		if inst.Ref.Kind == fact.RefContainer {
			diagnose(collector.LevelInfo, "unresolved_value", "an OpenVPN runs in a container, whose networks are not looked at")
			continue
		}
		r := running{ref: inst.Ref}
		if file := configPath(inst.Ref); file == "" {
			diagnose(collector.LevelInfo, "unresolved_value", "where the configuration of an OpenVPN is cannot be known")
		} else if data, err := inst.FS.ReadFile(ctx, file); err == nil {
			var ok bool
			if r.config, ok = parse(data); !ok {
				diagnose(collector.LevelWarning, "parse_error", "the configuration of an OpenVPN was not fully understood")
			}
		} else if ctx.Err() != nil {
			return res, ctx.Err()
		} else if errors.Is(err, fs.ErrPermission) {
			r.denied = true
			diagnose(collector.LevelWarning, "permission_denied", "the configuration of an OpenVPN is not readable")
		} else {
			diagnose(collector.LevelWarning, "unresolved_value", "the configuration of an OpenVPN could not be read")
		}
		found = append(found, r)
	}

	taken := map[string]bool{}
	for _, r := range found {
		name := r.iface(addresses)
		if name == "" && len(found) == 1 && r.denied {
			if name = onlyTunnel(addresses); name != "" {
				diagnose(collector.LevelInfo, "unresolved_value", "the only tunnel of the machine is taken for that of OpenVPN")
			}
		}
		if name == "" {
			diagnose(collector.LevelInfo, "unresolved_value", "the interface of an OpenVPN is not known")
			continue
		}
		if taken[name] {
			continue
		}
		taken[name] = true
		vpn := fact.VPN{Tool: "openvpn", Interface: name, Exempt: exempt, By: r.ref}
		for _, n := range r.networks {
			vpn.Networks = append(vpn.Networks, n.String())
		}
		res.Facts = append(res.Facts, vpn)
	}
	return res, nil
}

// configPath finds the configuration by the name of the unit. A command line would
// tell more, but can hold secrets.
func configPath(ref fact.Ref) string {
	kind, name, ok := strings.Cut(strings.TrimSuffix(ref.ID, ".service"), "@")
	if ref.Kind != fact.RefUnit || !ok || directories[kind] == "" || !safeName.MatchString(name) {
		return ""
	}
	return directories[kind] + name + ".conf"
}

type config struct {
	device   string
	networks []netip.Prefix
}

// iface returns the interface of a configuration, among those that exist. "dev tun"
// takes the first number that is free, so its network tells which one it is.
func (c config) iface(addresses map[string][]netip.Addr) string {
	if c.device != "" && c.device != "tun" && c.device != "tap" {
		if addresses[c.device] == nil {
			return ""
		}
		return c.device
	}
	var names []string
	for name, all := range addresses {
		if numbered.MatchString(name) && slices.ContainsFunc(all, func(a netip.Addr) bool {
			return slices.ContainsFunc(c.networks, func(n netip.Prefix) bool { return n.Contains(a) })
		}) {
			names = append(names, name)
		}
	}
	if len(names) != 1 {
		return ""
	}
	return names[0]
}

func onlyTunnel(addresses map[string][]netip.Addr) (only string) {
	for name := range addresses {
		if numbered.MatchString(name) && strings.HasPrefix(name, "tun") {
			if only != "" {
				return ""
			}
			only = name
		}
	}
	return only
}

// parse only reads the interface and the networks. The file can also hold private keys,
// between lines such as <key> and </key>, and passwords.
func parse(data []byte) (c config, ok bool) {
	inside := "" // the end of the block
	lines := bufio.NewScanner(bytes.NewReader(data))
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if inside != "" {
			if line == inside {
				inside = ""
			}
			continue
		}
		if strings.HasPrefix(line, "<") {
			inside = "</" + strings.TrimPrefix(line, "<")
			continue
		}
		if i := strings.IndexAny(line, "#;"); i >= 0 {
			line = line[:i]
		}
		args := strings.Fields(line)
		if len(args) < 2 {
			continue
		}
		value := strings.Trim(args[1], `"'`)
		switch args[0] {
		case "dev":
			if device.MatchString(value) {
				c.device = value
			}
		case "server": // network and mask
			if len(args) > 2 {
				c.add(value, strings.Trim(args[2], `"'`))
			}
		case "server-ipv6":
			if n, err := netip.ParsePrefix(value); err == nil {
				c.networks = append(c.networks, n.Masked())
			}
		}
	}
	return c, lines.Err() == nil
}

func (c *config) add(address, mask string) {
	a, err := netip.ParseAddr(address)
	m := net.ParseIP(mask).To4()
	if err != nil || !a.Is4() || m == nil {
		return
	}
	if ones, bits := net.IPMask(m).Size(); bits != 0 {
		c.networks = append(c.networks, netip.PrefixFrom(a, ones).Masked())
	}
}
