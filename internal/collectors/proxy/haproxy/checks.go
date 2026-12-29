package haproxy

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return append(proxy.Checks("haproxy"), check.Check{
		Code: "haproxy_stats_open", Level: check.Info,
		Message: "probably shows its statistics to everyone: the usual port for them is open.",
		Fix:     "Bind that port to 127.0.0.1 or a VPN, or protect it with stats auth.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return check.Runs(n, "haproxy") && check.HasOpen(n, 8404, 1936)
		},
	})
}
