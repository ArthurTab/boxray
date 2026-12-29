package process

import (
	"slices"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "outside_service", Level: check.Info,
		Message: "has open ports, but was started by hand: nothing known starts it again after a reboot.",
		Fix:     "Run it as a systemd service or in a container.",
		Node: func(_ *check.Machine, n check.Node) bool {
			// sshd listens for those who forward a port.
			return n.Kind == "process" && n.Session && n.Attributes["managed_by"] == "" && !check.Runs(n, "sshd", "sshd-session") &&
				slices.ContainsFunc(n.Listens, func(l check.Listen) bool {
					// Editors and the like take any free port for a while.
					return l.Protocol == "tcp" && (l.Port < 32768 || l.Reach != "loopback")
				})
		},
	}}
}
