package systemd

import (
	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{
		{
			Code: "unit_failed", Level: check.Critical,
			Message: "has failed.",
			Fix:     "Read why with journalctl -u and its name, then start it again.",
			Node:    func(_ *check.Machine, n check.Node) bool { return n.Kind == "unit" && n.State == "failed" },
		},
		{
			Code: "unit_restarting", Level: check.Critical,
			Message: "keeps stopping: it was waiting to be started again.",
			Fix:     "Read why it stops with journalctl -u and its name.",
			Node:    func(_ *check.Machine, n check.Node) bool { return n.Kind == "unit" && n.State == "auto-restart" },
		},
	}
}
