package share

import (
	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "file_share_open", Level: check.Info,
		Message: "offers files on a port that is open to everyone. That is fine at home, but not on a machine with a public address.",
		Fix:     "Only let your own network or a VPN reach ports 139 and 445.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return n.Attributes["shares"] != "" && check.HasOpen(n, 139, 445)
		},
	}}
}
