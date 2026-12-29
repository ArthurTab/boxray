package datastore

import (
	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "database_open", Level: check.Critical,
		Message: "is a database that listens on every address, and no known firewall rule stops other machines.",
		Fix:     "Make it listen on 127.0.0.1, or publish its port there if it is in a container. Containers of the same network need no published port.",
		Node:    func(_ *check.Machine, n check.Node) bool { return n.Attributes["datastore"] != "" && check.HasOpen(n) },
	}}
}
