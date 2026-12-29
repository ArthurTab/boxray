package firewalld

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/firewall"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return firewall.Checks("firewalld")
}
