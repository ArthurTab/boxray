package podman

import (
	"github.com/ArthurTab/boxray/internal/check"
	"github.com/ArthurTab/boxray/internal/collector/container"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return container.Checks("podman")
}
