package caddy

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return append(proxy.Checks("caddy"), check.Check{
		Code: "caddy_admin_open", Level: check.Critical,
		Message: "lets everyone change what it serves: its admin API is open.",
		Fix:     "Leave the option admin at its default, localhost:2019, and do not publish that port.",
		Node:    func(_ *check.Machine, n check.Node) bool { return check.Runs(n, programs...) && check.HasOpen(n, 2019) },
	})
}
