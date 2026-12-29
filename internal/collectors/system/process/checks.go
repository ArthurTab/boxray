package process

import (
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "outside_service", Level: check.Info, Absence: true,
		Message: "has open ports, but was started by hand: nothing known starts it again after a reboot.",
		Fix:     "Run it as a systemd service or in a container.",
		Node: func(m *check.Machine, n check.Node) bool {
			session := n.Kind == "unit" && strings.HasPrefix(n.Name, "session-") && strings.HasSuffix(n.Name, ".scope")
			alone := n.Kind == "process" && n.Attributes["managed_by"] == ""
			// Without cgroups, everything looks alone.
			return (session || alone) && len(n.Listens) > 0 &&
				m.Any(func(n check.Node) bool { return n.Kind == "unit" && len(n.Programs) > 0 })
		},
	}}
}
