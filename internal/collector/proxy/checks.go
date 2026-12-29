package proxy

import (
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks describes what can be wrong with what a proxy leads to. collector is the
// name of the collector that found the routes.
func Checks(collector string) []check.Check {
	return []check.Check{{
		Code: "port_beside_proxy", Level: check.Info,
		Message: "can also be reached without its proxy, so without its HTTPS and its rules: one of its ports is open to everyone.",
		Fix:     "Publish the port on 127.0.0.1, or not at all if the proxy is on the same container network.",
		Node:    beside(collector),
	}}
}

// TunnelChecks is the same for a tunnel. private means that it only leads there from
// a private network.
func TunnelChecks(collector string, private bool) []check.Check {
	checks := []check.Check{{
		Code: "port_beside_tunnel", Level: check.Info,
		Message: "can also be reached without its tunnel: one of its ports is open to everyone.",
		Fix:     "Publish the port on 127.0.0.1, or not at all if the tunnel is on the same container network.",
		Node:    beside(collector),
	}}
	if private {
		return checks
	}
	return append(checks, check.Check{
		Code: "database_in_tunnel", Level: check.Warning,
		Message: "is a database that a tunnel makes reachable from outside.",
		Fix:     "Take it out of the tunnel and use a VPN, or make sure that the tunnel asks who connects.",
		Node: func(m *check.Machine, n check.Node) bool {
			return isDatabase(n) && isTarget(m, n, collector)
		},
	})
}

// isDatabase leaves out those that people and programs elsewhere commonly use, and
// programs that have several databases inside, such as GitLab.
func isDatabase(n check.Node) bool {
	engine := n.Attributes["datastore"]
	return engine != "" && !strings.Contains(engine, ",") && !slices.Contains([]string{"minio", "garage", "seaweedfs", "prometheus", "loki", "victoriametrics", "mosquitto", "rabbitmq", "nats"}, engine)
}

func isTarget(m *check.Machine, n check.Node, collector string) bool {
	return slices.ContainsFunc(m.To(n), func(e check.Edge) bool {
		return e.Kind == "routes_to" && slices.ContainsFunc(e.Evidence, func(ev check.Evidence) bool { return ev.Collector == collector })
	})
}

func beside(collector string) func(m *check.Machine, n check.Node) bool {
	return func(m *check.Machine, n check.Node) bool {
		// Another proxy is meant to be open, and there are other checks for databases
		// and for ports that bypass a firewall.
		isProxy := slices.ContainsFunc(m.From(n), func(e check.Edge) bool { return e.Kind == "routes_to" })
		return !isProxy && n.Attributes["datastore"] == "" && isTarget(m, n, collector) &&
			slices.ContainsFunc(n.Listens, func(l check.Listen) bool {
				return check.IsOpen(l) && l.Protocol == "tcp" && l.Port != 80 && l.Port != 443 && l.Firewall != "bypassed"
			})
	}
}
