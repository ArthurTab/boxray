package socket

import (
	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "clear_text_login", Level: check.Critical,
		Message: "takes logins without encryption, on a port of telnet or rlogin that is open to everyone.",
		Fix:     "Use SSH instead, and stop this service.",
		Node:    func(_ *check.Machine, n check.Node) bool { return check.HasOpen(n, 23, 512, 513) },
	}}
}
