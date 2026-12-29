package docker

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/container"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return append(container.Checks("docker"), check.Check{
		Code: "docker_api_open", Level: check.Critical,
		Message: "lets everyone take control of this machine: its API is open without any password.",
		Fix:     "Remove tcp:// from the hosts of dockerd, and use ssh:// from other machines.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return check.Runs(n, "dockerd") && check.HasOpen(n, 2375)
		},
	})
}
