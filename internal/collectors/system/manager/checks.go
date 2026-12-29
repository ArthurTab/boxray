package manager

import (
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		// Supervisor is meant to run as root, and to start programs as others.
		Code: "app_as_root", Level: check.Info,
		Message: "runs as root: a flaw in it would give the whole machine away.",
		Fix:     "Run PM2 as an ordinary user, with a proxy in front for ports 80 and 443.",
		Node:    func(_ *check.Machine, n check.Node) bool { return strings.HasPrefix(n.ID, "process:pm2/root/") },
	}}
}
