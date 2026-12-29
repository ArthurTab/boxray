package wireguard

import (
	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "vpn_without_peers", Level: check.Info,
		Message: "is a VPN that no device can use: it has no peer.",
		Fix:     "Add the devices to its configuration, or remove it.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return n.Kind == "vpn" && n.Attributes["type"] == "wireguard" && n.Attributes["peers"] == "0"
		},
	}}
}
