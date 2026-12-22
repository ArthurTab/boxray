package ufw

import (
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type parsed struct {
	rules  []fact.FirewallRule
	custom int  // rules that can matter and were not understood
	docker bool // there are rules for the ports of containers
}

// parseUser reads the rules added with the ufw command. It keeps each in a comment
// before the iptables rules made from it:
//
//	### tuple ### allow tcp 22 0.0.0.0/0 any 10.0.0.0/8 in_eth0 comment=6869
//
// The fields are the action, protocol, port, destination, source port, source, then
// for application profiles their two names, and the direction. The comment is
// free text, and is dropped.
func parseUser(data []byte) (p parsed) {
	for line := range strings.Lines(string(data)) {
		p.docker = p.docker || strings.Contains(line, "DOCKER")
		tuple, ok := strings.CutPrefix(strings.TrimSpace(line), "### tuple ###")
		if !ok {
			continue
		}
		tuple, _, _ = strings.Cut(tuple, " comment=")
		f := strings.Fields(tuple)
		if len(f) != 7 && len(f) != 9 {
			p.custom++
			continue
		}
		direction := f[len(f)-1]
		// "route:" is for what the machine forwards, not for its own ports.
		if strings.HasPrefix(f[0], "route:") || direction == "out" || strings.HasPrefix(direction, "out_") {
			continue
		}
		action, _, _ := strings.Cut(f[0], "_") // "allow_log"
		iface, bound := strings.CutPrefix(direction, "in_")
		if !bound {
			iface = ""
		}
		r, ok := rule(action, f[1], f[2], f[3], f[4], f[5], iface)
		if !ok || !bound && direction != "in" {
			p.custom++
			continue
		}
		p.rules = append(p.rules, r)
	}
	return p
}

// rule checks each field, so that nothing else than a rule reaches the result.
func rule(action, protocol, to, toAddress, from, fromAddress, iface string) (fact.FirewallRule, bool) {
	return collector.CheckRule(fact.FirewallRule{
		Action: action, Protocol: protocol, Ports: to, SourcePorts: from, From: fromAddress, To: toAddress, Interface: iface,
	})
}

// parseFile reads before.rules or after.rules, where people add what the command
// cannot do, in the format of iptables-restore. Only simple rules are understood.
func parseFile(data []byte) (p parsed) {
	table := ""
	for line := range strings.Lines(string(data)) {
		line = strings.TrimSpace(line)
		f := strings.Fields(line)
		switch {
		case len(f) == 0 || f[0][0] == '#' || f[0] == "COMMIT":
			continue
		case f[0][0] == '*':
			table = f[0][1:]
			continue
		case f[0][0] == ':':
			// A chain and its default policy, which "-" stands for in a new one.
			p.docker = p.docker || strings.Contains(f[0], "DOCKER")
			if len(f) > 1 && (f[1] == "DROP" || f[1] == "REJECT") {
				p.custom++
			}
			continue
		case f[0] != "-A" || len(f) < 2:
			p.custom++
			continue
		}
		chain := f[1]
		if strings.Contains(line, "DOCKER") {
			p.docker = true
		}
		switch table {
		case "filter":
		case "nat":
			// Redirecting changes which port the rules see. Sharing a connection
			// does not.
			if chain != "POSTROUTING" && chain != "OUTPUT" {
				p.custom++
			}
			continue
		default:
			p.custom++
			continue
		}
		base := strings.Replace(chain, "ufw6-", "ufw-", 1)
		switch {
		case strings.HasSuffix(base, "-forward") || strings.HasSuffix(base, "-output") || base == "FORWARD" || base == "OUTPUT" || strings.HasPrefix(base, "DOCKER"):
			continue
		case base == "ufw-not-local" && stockNotLocal[strings.Join(f[2:], " ")]:
			continue
		case base != "ufw-before-input" && base != "ufw-after-input":
			p.custom++
			continue
		}
		r, kind := parseOptions(f[2:])
		switch kind {
		case collector.SimpleRule:
			p.rules = append(p.rules, r)
		case collector.UnknownRule:
			p.custom++
		}
	}
	return p
}

// stockNotLocal drops what is not for the machine.
var stockNotLocal = map[string]bool{
	"-m addrtype --dst-type LOCAL -j RETURN":                      true,
	"-m addrtype --dst-type MULTICAST -j RETURN":                  true,
	"-m addrtype --dst-type BROADCAST -j RETURN":                  true,
	"-m limit --limit 3/min --limit-burst 10 -j ufw-logging-deny": true,
	"-j DROP": true,
}

// parseOptions reads the options of a rule for incoming traffic.
func parseOptions(f []string) (fact.FirewallRule, collector.RuleKind) {
	options := strings.Join(f, " ")
	switch options {
	case "-j ufw-not-local", "-m rt --rt-type 0 -j DROP":
		return fact.FirewallRule{}, collector.IrrelevantRule
	}
	// The policy decides, only without a line in the log. What is invalid is not a
	// connection.
	for _, target := range []string{"-j ufw-skip-to-policy-input", "-j ufw6-skip-to-policy-input", "--ctstate INVALID -j ufw-logging-deny", "--ctstate INVALID -j ufw6-logging-deny"} {
		if strings.HasSuffix(options, target) {
			return fact.FirewallRule{}, collector.IrrelevantRule
		}
	}
	return collector.ParseIptables(f)
}
