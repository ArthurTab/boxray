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
			// Some systems install one without turning it on.
			Code: "firewall_off", Level: check.Info,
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
			Code: "port_bypasses_firewall", Level: check.Warning,
			Message: "has a port that is open to everyone, although the firewall does not let everyone in there: containers go around the firewall.",
			Fix:     "Publish the port on 127.0.0.1 if only this machine needs it. If it is meant to be open, add a rule that lets everyone in.",
			Node: func(m *check.Machine, n check.Node) bool {
				i := slices.IndexFunc(m.Firewalls, func(f check.Firewall) bool {
					return f.Tool == tool && f.Active && f.Family == "ipv4" && len(f.BypassedBy) > 0
				})
				return i >= 0 && slices.ContainsFunc(n.Listens, func(l check.Listen) bool {
					return l.Firewall == "bypassed" && check.IsOpen(l) && surprises(m, m.Firewalls[i], l)
				})
			},
		},
	}
}

func refuses(action string) bool { return action == "deny" || action == "reject" }

// surprises tells whether whoever wrote the rules probably believes that not everyone
// can reach a port.
func surprises(m *check.Machine, f check.Firewall, l check.Listen) bool {
	chosen := false // some can, by a rule for this port
	for _, r := range f.Rules {
		if r.Protocol != "" && r.Protocol != l.Protocol || r.Ports != "" && !hasPort(r.Ports, l.Port) {
			continue
		}
		vpn := m.Any(func(n check.Node) bool { return n.Kind == "vpn" && n.Name == r.Interface })
		switch {
		case refuses(r.Action):
			if r.From+r.To+r.Interface+r.SourcePorts == "" {
				return r.Ports != "" || chosen || !isWeb(l)
			}
		case r.From == "" && r.SourcePorts == "" && !vpn:
			return false
		case r.Ports != "":
			chosen = true
		}
	}
	return refuses(f.Incoming) && (chosen || !isWeb(l))
}

// isWeb tells whether a port is meant to be open unless a rule says otherwise.
func isWeb(l check.Listen) bool { return l.Port == 80 || l.Port == 443 }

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
