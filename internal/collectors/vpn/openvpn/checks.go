package openvpn

import (
	"slices"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		// A client does not need its port, and cannot be told from a server here.
		Code: "vpn_port_blocked", Level: check.Info,
		Message: "has a port that the firewall blocks: if devices connect to this VPN, they cannot.",
		Fix:     "Let the port in, unless this machine only connects to a VPN elsewhere.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return check.Runs(n, "openvpn") && slices.ContainsFunc(n.Listens, func(l check.Listen) bool { return l.Firewall == "blocked" })
		},
	}}
}
