package certificate

import (
	"time"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{
		{
			Code: "certificate_expired", Level: check.Critical,
			Message: "has a certificate on this machine that expired.",
			Fix:     "Renew it, then find out why the tool that obtained it did not.",
			Node: func(m *check.Machine, n check.Node) bool {
				left, _, ok := life(m, n)
				return ok && left <= 0
			},
		},
		{
			Code: "certificate_expires_soon", Level: check.Warning,
			Message: "has a certificate that expires soon and should have been renewed already.",
			Fix:     "Look at the logs of the tool that obtained it: its renewals probably fail.",
			Node: func(m *check.Machine, n check.Node) bool {
				left, whole, ok := life(m, n)
				soon := 14 * 24 * time.Hour
				// Tools renew when a third of its life is left, which can be days or hours.
				if whole > 0 {
					soon = min(soon, whole/6)
				}
				return ok && left > 0 && left < soon
			},
		},
	}
}

// life tells how long the certificate of a domain is still valid at the time of the
// scan, and for how long it was made, or 0.
func life(m *check.Machine, n check.Node) (left, whole time.Duration, ok bool) {
	end, err := time.Parse(time.RFC3339, n.Attributes["certificate_expires"])
	if err != nil {
		return 0, 0, false
	}
	if start, err := time.Parse(time.RFC3339, n.Attributes["certificate_issued"]); err == nil {
		whole = end.Sub(start)
	}
	return end.Sub(m.At), whole, true
}
