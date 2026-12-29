package sshd

import (
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{
		{
			Code: "root_password_login", Level: check.Critical,
			Message: "lets root log in with a password: a key is much safer.",
			Fix:     "Check that you can log in with a key, then set PermitRootLogin to prohibit-password.",
			Node: func(_ *check.Machine, n check.Node) bool {
				// A socket of systemd can listen for it.
				return n.Attributes["root_login"] == "yes" && (len(n.Listens) == 0 || check.HasOpen(n))
			},
		},
		{
			Code: "ssh_password_guessing", Level: check.Info, Absence: true, Needs: []string{"process"},
			Message: "accepts passwords from everyone, and boxray sees nothing that stops those who try many.",
			Fix:     "Check that you can log in with a key, then set PasswordAuthentication to no. Otherwise, install fail2ban or CrowdSec.",
			Node: func(m *check.Machine, n check.Node) bool {
				return n.Attributes["password_login"] == "yes" && n.Attributes["root_login"] != "yes" && check.HasOpen(n) && !m.Any(guards)
			},
		},
	}
}

// guards tells whether something may ban those who try passwords. fail2ban counts
// when its jails are not known.
func guards(n check.Node) bool {
	jails := n.Attributes["jails"]
	return strings.Contains(jails, "ssh") || check.Runs(n, "fail2ban-server") && jails == "" || check.Runs(n, "crowdsec", "sshguard")
}
