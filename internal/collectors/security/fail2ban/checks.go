package fail2ban

import (
	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "fail2ban_without_jail", Level: check.Warning, Absence: true,
		Message: "watches nothing: it has no active jail.",
		Fix:     "Turn on those of what runs here in /etc/fail2ban/jail.local, such as sshd.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return check.Runs(n, "fail2ban-server") && n.Attributes["jails"] == ""
		},
	}}
}
