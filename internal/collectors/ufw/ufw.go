// Package ufw reads the rules of UFW, the firewall of Ubuntu and Debian.
package ufw

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

// maxRules limits the rules of one family. Each is compared with each port.
const maxRules = 1000

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "ufw", Summary: "UFW firewall: its rules, and what skips them", Phase: collector.Service}
}

// Collect reads files instead of running `ufw status`, which starts iptables and
// gives a text for people.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	diagnose := func(code, message string) {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{Level: collector.LevelWarning, Code: code, Message: message})
	}
	// Removing the package leaves /etc/ufw.
	if _, err := in.Host.ReadFile(ctx, "/usr/sbin/ufw"); errors.Is(err, fs.ErrNotExist) {
		return res, collector.ErrAbsent
	}
	main, err := in.Host.ReadFile(ctx, "/etc/ufw/ufw.conf")
	if err != nil {
		return res, fmt.Errorf("read ufw.conf: %w", err)
	}
	defaults, err := in.Host.ReadFile(ctx, "/etc/default/ufw")
	if err != nil {
		return res, fmt.Errorf("read the defaults of ufw: %w", err)
	}
	active := strings.EqualFold(setting(main, "ENABLED"), "yes")
	incoming := map[string]string{"DROP": "deny", "REJECT": "reject", "ACCEPT": "allow"}[strings.ToUpper(setting(defaults, "DEFAULT_INPUT_POLICY"))]
	if !active {
		// Rules that are not applied would only mislead.
		for _, family := range []string{"ipv4", "ipv6"} {
			res.Facts = append(res.Facts, fact.Firewall{Tool: "ufw", Family: family})
		}
		return res, nil
	}

	other := otherFirewall(in.Known)
	if other != "" {
		diagnose("unresolved_value", other+" is active too, so what the firewall does with each port is not known")
	}
	stopped := notLoaded(in.Known)
	if stopped {
		diagnose("not_running", "it is enabled, but ufw.service is not started, so its rules are probably not applied")
	}
	r := reader{ctx: ctx, in: in}
	v4 := fact.Firewall{Tool: "ufw", Family: "ipv4", Active: true, Incoming: incoming}
	r.fill(&v4, "before.rules", "user.rules", "after.rules")
	v6 := fact.Firewall{Tool: "ufw", Family: "ipv6", Active: true, Incoming: "deny"}
	if strings.EqualFold(setting(defaults, "IPV6"), "yes") {
		v6.Incoming = incoming
		r.fill(&v6, "before6.rules", "user6.rules", "after6.rules")
	} // else UFW drops all of IPv6
	v4.Incomplete = v4.Incomplete || other != "" || stopped
	v6.Incomplete = v6.Incomplete || other != "" || stopped
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	if r.readable && !v4.Incomplete && r.dockerSkips() {
		if r.dockerRules {
			res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
				Level: collector.LevelInfo, Code: "unresolved_value",
				Message: "there are rules for the ports that Docker publishes, which are not read: whether those ports are filtered is not known",
			})
		} else {
			v4.Bypass = []string{"docker"}
		}
	}
	res.Facts = append(res.Facts, v4, v6)

	if r.denied {
		diagnose("permission_denied", "the rules are only readable by root, so what the firewall does with each port is not known; run with --sudo")
	}
	if r.missing {
		diagnose("unresolved_value", "some files of rules are missing, so what the firewall does with each port is not known")
	}
	if r.custom > 0 {
		diagnose("unresolved_value", fmt.Sprintf("%d rules written by hand were not understood, so what the firewall does with each port is not known", r.custom))
	}
	if r.tooMany {
		diagnose("parse_error", "there are too many rules, so what the firewall does with each port is not known")
	}
	if incoming == "" {
		diagnose("parse_error", "the default policy for incoming traffic was not understood")
	}
	return res, nil
}

// setting returns a variable of a file that a shell reads.
func setting(data []byte, name string) (value string) {
	for line := range strings.Lines(string(data)) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), name+"="); ok {
			value = strings.Trim(v, `"'`)
		}
	}
	return value
}

// otherFirewall returns a unit that also loads rules.
func otherFirewall(known []fact.Fact) string {
	names := []string{"firewalld.service", "netfilter-persistent.service", "nftables.service"}
	found := ""
	for _, f := range known {
		// nftables.service loads its rules, then exits.
		if u, ok := f.(fact.Unit); ok && slices.Contains(names, u.Name) && (u.State == "running" || u.State == "exited") {
			if found == "" || u.Name < found {
				found = u.Name
			}
		}
	}
	return found
}

// notLoaded tells whether systemd did not load the rules: ENABLED stays "yes" when
// the unit is stopped, which opens everything. The command ufw can still have
// loaded them, so this is a doubt, not a proof.
func notLoaded(known []fact.Fact) bool {
	units := false
	for _, f := range known {
		if u, ok := f.(fact.Unit); ok {
			units = true
			if u.Name == "ufw.service" {
				return u.State != "exited" && u.State != "running"
			}
		}
	}
	return units
}

type reader struct {
	ctx context.Context
	in  collector.Input

	readable    bool // the files that could hold rules for Docker were read
	denied      bool
	missing     bool
	tooMany     bool
	custom      int
	dockerRules bool // someone filters the ports of containers
}

// fill reads the files of one family in the order in which UFW applies them.
func (r *reader) fill(f *fact.Firewall, names ...string) {
	ok := true
	for _, name := range names {
		data, err := r.in.Host.ReadFile(r.ctx, "/etc/ufw/"+name)
		if err != nil {
			ok, f.Incomplete = false, true
			if errors.Is(err, fs.ErrPermission) {
				r.denied = true
			} else {
				r.missing = true
			}
			continue
		}
		parsed := parseFile(data)
		if strings.HasPrefix(name, "user") {
			parsed = parseUser(data)
		}
		f.Rules = append(f.Rules, parsed.rules...)
		r.custom += parsed.custom
		r.dockerRules = r.dockerRules || parsed.docker
		f.Incomplete = f.Incomplete || parsed.custom > 0
	}
	if len(f.Rules) > maxRules {
		f.Rules, f.Incomplete, r.tooMany = f.Rules[:maxRules], true, true
	}
	if f.Family == "ipv4" {
		r.readable = ok
	}
}

// dockerSkips tells whether Docker redirects the ports that it publishes, which
// happens before the rules of UFW. With nftables, those of UFW for what the machine
// forwards still apply.
//
// ponytail: the option --iptables=false of dockerd is missed, as arguments are
// never read.
func (r *reader) dockerSkips() bool {
	if !slices.ContainsFunc(r.in.Known, func(f fact.Fact) bool { c, ok := f.(fact.Container); return ok && c.Runtime == "docker" }) {
		return false
	}
	data, err := r.in.Host.ReadFile(r.ctx, "/etc/docker/daemon.json")
	if errors.Is(err, fs.ErrNotExist) {
		return true
	}
	var c struct {
		Iptables *bool  `json:"iptables"`
		Backend  string `json:"firewall-backend"`
	}
	return err == nil && json.Unmarshal(data, &c) == nil && (c.Iptables == nil || *c.Iptables) && c.Backend != "nftables"
}
