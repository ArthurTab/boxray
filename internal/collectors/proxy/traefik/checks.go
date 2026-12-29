package traefik

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return append(proxy.Checks("traefik"), check.Check{
		Code: "traefik_dashboard_open", Level: check.Info,
		Message: "has port 8080 open to everyone, which shows its dashboard if api.insecure is on.",
		Fix:     "Turn api.insecure off, or do not publish the port.",
		Node:    func(_ *check.Machine, n check.Node) bool { return check.Runs(n, "traefik") && check.HasOpen(n, 8080) },
	})
}
