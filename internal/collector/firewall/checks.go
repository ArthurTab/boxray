package firewall

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks describes what can be wrong with a firewall.
func Checks(tool string) []check.Check {
	return []check.Check{
		{
			// One that is installed was probably meant to work, unless another took over.
			Code: "firewall_off", Level: check.Warning,
			Message: "The firewall is installed but not active: nothing filters what enters this machine, unless something that boxray does not read does.",
			Fix:     "Let SSH in first, then turn it on.",
			Machine: func(m *check.Machine) bool {
				return slices.ContainsFunc(m.Firewalls, func(f check.Firewall) bool { return f.Tool == tool }) &&
					!slices.ContainsFunc(m.Firewalls, func(f check.Firewall) bool { return f.Active })
			},
		},
		{
			Code: "firewall_lets_all_in", Level: check.Warning,
			Message: "The firewall is active but blocks nothing: it lets in all that has no rule, and no rule refuses anything.",
			Fix:     "Let SSH in and what must stay open, then refuse the rest by default.",
			Machine: func(m *check.Machine) bool {
				return slices.ContainsFunc(m.Firewalls, func(f check.Firewall) bool {
					return f.Tool == tool && f.Active && !f.Incomplete && f.Incoming == "allow" &&
						!slices.ContainsFunc(f.Rules, func(r check.FirewallRule) bool { return refuses(r.Action) })
				})
			},
		},
		{
			// Databases have their own check, and a site is meant to be open.
			Code: "port_bypasses_firewall", Level: check.Warning,
			Message: "has a port that is open to everyone, although the firewall has no rule for it: containers go around the firewall.",
			Fix:     "Publish the port on 127.0.0.1 if only this machine needs it. If it is meant to be open, add a rule that says so.",
			Node: func(m *check.Machine, n check.Node) bool {
				i := slices.IndexFunc(m.Firewalls, func(f check.Firewall) bool {
					return f.Tool == tool && f.Active && f.Family == "ipv4" && len(f.BypassedBy) > 0 && refuses(f.Incoming)
				})
				return i >= 0 && n.Attributes["datastore"] == "" && slices.ContainsFunc(n.Listens, func(l check.Listen) bool {
					return l.Firewall == "bypassed" && check.IsOpen(l) && l.Port != 80 && l.Port != 443 && !expects(m.Firewalls[i], l)
				})
			},
		},
	}
}

func refuses(action string) bool { return action == "deny" || action == "reject" }

// expects tells whether a rule lets a port in: whoever wrote it knows about it.
func expects(f check.Firewall, l check.Listen) bool {
	return slices.ContainsFunc(f.Rules, func(r check.FirewallRule) bool {
		return !refuses(r.Action) && (r.Protocol == "" || r.Protocol == l.Protocol) && r.Ports != "" && hasPort(r.Ports, l.Port)
	})
}

// hasPort reads "22", "80,443" and "6000:6007".
func hasPort(ports string, port uint16) bool {
	return slices.ContainsFunc(strings.Split(ports, ","), func(s string) bool {
		first, last, several := strings.Cut(s, ":")
		if !several {
			last = first
		}
		from, err1 := strconv.Atoi(first)
		to, err2 := strconv.Atoi(last)
		return err1 == nil && err2 == nil && from <= int(port) && int(port) <= to
	})
}
