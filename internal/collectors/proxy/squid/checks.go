package squid

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return append(proxy.Checks("squid"), check.Check{
		Code: "open_relay", Level: check.Warning,
		Message: "may let anyone browse through this machine: its port is open to everyone.",
		Fix:     "Only let in your own networks with http_access, and close the port to others.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return check.Runs(n, "squid") && check.HasOpen(n, 3128, 8080)
		},
	})
}
