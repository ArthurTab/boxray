package envoy

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return append(proxy.Checks("envoy"), check.Check{
		Code: "envoy_admin_open", Level: check.Critical,
		Message: "lets everyone read its configuration and stop it: its admin port is open.",
		Fix:     "Bind the address of admin to 127.0.0.1.",
		Node:    func(_ *check.Machine, n check.Node) bool { return check.Runs(n, "envoy") && check.HasOpen(n, 9901) },
	})
}
