// Package firewall has what collectors of firewalls share.
package firewall

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

var (
	rulePorts    = regexp.MustCompile(`^\d{1,5}(:\d{1,5})?(,\d{1,5}(:\d{1,5})?)*$`)
	ruleDevice   = regexp.MustCompile(`^[\w.@:+-]{1,15}$`)
	ruleProtocol = regexp.MustCompile(`^[a-z0-9]{1,10}$`)
)

// Check makes "any" values empty, and tells whether each field is what it should
// be: nothing else than a rule may reach the result.
func Check(r fact.FirewallRule) (fact.FirewallRule, bool) {
	for _, s := range []*string{&r.Protocol, &r.Ports, &r.SourcePorts, &r.From, &r.To, &r.Interface} {
		if *s == "any" || *s == "0.0.0.0/0" || *s == "::/0" {
			*s = ""
		}
	}
	ok := slices.Contains([]string{"allow", "deny", "reject", "limit"}, r.Action) &&
		(r.Protocol == "" || ruleProtocol.MatchString(r.Protocol)) &&
		(r.Ports == "" || rulePorts.MatchString(r.Ports)) && (r.SourcePorts == "" || rulePorts.MatchString(r.SourcePorts)) &&
		isNetwork(r.From) && isNetwork(r.To) && (r.Interface == "" || ruleDevice.MatchString(r.Interface))
	return r, ok
}

func isNetwork(s string) bool {
	_, err := netip.ParseAddr(s)
	_, err2 := netip.ParsePrefix(s)
	return s == "" || err == nil || err2 == nil
}

// RuleKind tells what a rule means for the first packet of a connection to a port.
type RuleKind int

const (
	UnknownRule    RuleKind = iota // not understood: it may decide
	IrrelevantRule                 // it never decides
	SimpleRule
)

// ParseIptables reads the options of an iptables rule for incoming traffic, without
// "-A" and the chain.
func ParseIptables(options []string) (r fact.FirewallRule, kind RuleKind) {
	if slices.Contains(options, "!") {
		return r, UnknownRule
	}
	// Whatever its other options are, a rule for ICMP is not about ports.
	if i := slices.Index(options, "-p"); i >= 0 && i+1 < len(options) && slices.Contains([]string{"icmp", "icmpv6", "ipv6-icmp", "1", "58"}, options[i+1]) {
		return r, IrrelevantRule
	}
	target, established, seen := "", false, map[string]bool{}
	for i := 0; i < len(options); i++ {
		name := options[i]
		if i+1 >= len(options) || seen[name] && name != "-m" {
			return r, UnknownRule
		}
		seen[name] = true
		i++
		value := options[i]
		switch name {
		case "-p":
			r.Protocol = map[string]string{"all": "any", "0": "any", "6": "tcp", "17": "udp"}[value]
			if r.Protocol == "" {
				r.Protocol = value
			}
		case "-s":
			r.From = value
		case "-d":
			r.To = value
		case "-i":
			r.Interface = value
		case "--dport", "--dports":
			r.Ports = value
		case "--sport", "--sports":
			r.SourcePorts = value
		case "--ctstate", "--state":
			established = !slices.Contains(strings.Split(value, ","), "NEW")
		case "-m":
			if !slices.Contains([]string{"tcp", "udp", "multiport", "conntrack", "state", "comment"}, value) {
				return r, UnknownRule
			}
		case "--comment", "--reject-with", "--log-prefix", "--log-level": // free text, or how to refuse
		case "-j":
			target = value
		default:
			return r, UnknownRule
		}
	}
	// Bans of fail2ban only stop the addresses that misbehave.
	if established || target == "LOG" || target == "NFLOG" || strings.HasPrefix(target, "f2b-") ||
		r.Interface == "lo" && target == "ACCEPT" {
		return fact.FirewallRule{}, IrrelevantRule
	}
	if r.Protocol != "" && r.Protocol != "any" && r.Protocol != "tcp" && r.Protocol != "udp" {
		return fact.FirewallRule{}, UnknownRule
	}
	r.Action = map[string]string{"ACCEPT": "allow", "DROP": "deny", "REJECT": "reject"}[target]
	r, ok := Check(r)
	if !ok {
		return fact.FirewallRule{}, UnknownRule
	}
	return r, SimpleRule
}

// DockerPublishes tells whether Docker redirects the ports that it publishes, which
// happens before the rules for incoming traffic. With nftables, rules for what the
// machine forwards still apply.
//
// ponytail: the option --iptables=false of dockerd is missed, as arguments are
// never read.
func DockerPublishes(ctx context.Context, in collector.Input) bool {
	if !slices.ContainsFunc(in.Known, func(f fact.Fact) bool {
		c, ok := f.(fact.Container)
		return ok && c.Runtime == "docker" && c.User == ""
	}) {
		return false
	}
	data, err := in.Host.ReadFile(ctx, "/etc/docker/daemon.json")
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	var c struct {
		Iptables *bool  `json:"iptables"`
		Backend  string `json:"firewall-backend"`
	}
	return err == nil && json.Unmarshal(data, &c) == nil && (c.Iptables == nil || *c.Iptables) && c.Backend != "nftables"
}

// ForContainers tells whether an address is only used inside the machine: loopback,
// or that of a container. Rules about it, as Docker adds, say nothing about the
// ports of the machine.
func ForContainers(known []fact.Fact, address string) bool {
	address = strings.TrimSuffix(address, "/32")
	if addr, err := netip.ParseAddr(address); err == nil && addr.IsLoopback() {
		return true
	}
	return slices.ContainsFunc(known, func(f fact.Fact) bool {
		c, ok := f.(fact.Container)
		return ok && slices.ContainsFunc(c.Networks, func(n fact.Network) bool { return n.IP != "" && n.IP == address })
	})
}

// Loaded tells whether a unit that loads rules, then often exits, did so.
func Loaded(known []fact.Fact, unit string) bool {
	return slices.ContainsFunc(known, func(f fact.Fact) bool {
		u, ok := f.(fact.Unit)
		return ok && u.Name == unit && (u.State == "running" || u.State == "exited")
	})
}

// MaxRules limits the rules of one firewall. Each is compared with each port.
const MaxRules = 1000

// Finish finishes the description of a firewall for both versions of IP:
// it limits the rules, and says when nothing can be concluded. filtered means that
// something may filter the ports that Docker publishes.
func Finish(ctx context.Context, in collector.Input, v4, v6 fact.Firewall, filtered bool) (res collector.Result) {
	for _, f := range []*fact.Firewall{&v4, &v6} {
		if len(f.Rules) > MaxRules {
			f.Rules, f.Incomplete = f.Rules[:MaxRules], true
		}
	}
	if v4.Incomplete || v6.Incomplete {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "unresolved_value", Message: "some rules were not read or not understood, so what the firewall does with each port is not known",
		})
	}
	if !v4.Incomplete && DockerPublishes(ctx, in) {
		if filtered {
			res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
				Level: collector.LevelInfo, Code: "unresolved_value", Message: "whether the firewall filters the ports that Docker publishes is not known",
			})
		} else {
			v4.Bypass = []string{"docker"}
		}
	}
	res.Facts = append(res.Facts, v4, v6)
	return res
}
