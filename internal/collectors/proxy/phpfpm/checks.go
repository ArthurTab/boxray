package phpfpm

import (
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{{
		Code: "php_fpm_open", Level: check.Critical,
		Message: "lets everyone run code on it: the port of PHP-FPM is open, and has no password.",
		Fix:     "Make it listen on 127.0.0.1 or a Unix socket, and do not publish its port.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return check.HasOpen(n, 9000) && slices.ContainsFunc(n.Programs, func(p string) bool { return strings.HasPrefix(p, "php-fpm") })
		},
	}}
}
