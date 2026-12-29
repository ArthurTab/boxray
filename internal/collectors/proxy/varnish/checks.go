package varnish

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return append(proxy.Checks("varnish"), check.Check{
		Code: "varnish_admin_open", Level: check.Critical,
		Message: "has its admin port open to everyone.",
		Fix:     "Give varnishd an address of this machine only: -T localhost:6082.",
		Node:    func(_ *check.Machine, n check.Node) bool { return check.Runs(n, "varnishd") && check.HasOpen(n, 6082) },
	})
}
