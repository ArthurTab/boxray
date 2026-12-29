package crowdsec

import (
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks implements collector.Checker.
func (Collector) Checks() []check.Check {
	return []check.Check{
		{
			Code: "crowdsec_blind", Level: check.Warning, Absence: true,
			Message: "watches nothing: it has no collection.",
			Fix:     "Install those of what runs here, such as crowdsecurity/linux and crowdsecurity/sshd.",
			Node: func(_ *check.Machine, n check.Node) bool {
				return check.Runs(n, "crowdsec") && n.Attributes["collections"] == ""
			},
		},
		{
			Code: "crowdsec_without_bouncer", Level: check.Info, Absence: true, Needs: []string{"docker", "systemd"},
			Message: "finds attackers, but boxray sees nothing here that blocks them.",
			Fix:     "Install a bouncer, such as the one for the firewall. Those inside a proxy or at a CDN are not visible to boxray.",
			Node: func(m *check.Machine, n check.Node) bool {
				return check.Runs(n, "crowdsec") && !m.Any(func(n check.Node) bool { return strings.Contains(n.Name, "bouncer") })
			},
		},
	}
}
