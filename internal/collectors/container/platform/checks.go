package platform

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/container"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{
		container.AdminPage(3000, "dokploy/dokploy", "caprover/caprover"),
		container.AdminPage(9000, "portainer/portainer-ce", "portainer/portainer-ee"), // 9443 has TLS
	}
}
