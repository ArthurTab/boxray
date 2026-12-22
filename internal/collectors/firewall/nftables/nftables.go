// Package nftables reads the rules that nftables.service loaded.
package nftables

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/firewall"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "nftables", Summary: "nftables firewall: its rules for incoming traffic", Phase: collector.Service}
}

// Collect only runs when a unit loaded rules: without it, those in the kernel are
// from Docker or another firewall, and asking loads a module.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	if !firewall.Loaded(in.Known, "nftables.service") {
		return collector.Result{}, collector.ErrAbsent
	}
	unknown := func(code, message string) (collector.Result, error) {
		res := collector.Result{Diagnostics: []collector.Diagnostic{{Level: collector.LevelWarning, Code: code, Message: message}}}
		for _, family := range []string{"ipv4", "ipv6"} {
			res.Facts = append(res.Facts, fact.Firewall{Tool: "nftables", Family: family, Active: true, Incomplete: true})
		}
		return res, nil
	}
	if !in.Host.Info().Elevated {
		return unknown("permission_denied", "the rules are only readable by root, so what the firewall does with each port is not known; run with --sudo")
	}
	// Terse: the sets can be long lists of addresses.
	out, err := in.Host.Run(ctx, host.Command{Args: []string{"nft", "-j", "-t", "list", "ruleset"}, Privileged: true})
	if ctx.Err() != nil {
		return collector.Result{}, ctx.Err()
	}
	if errors.Is(err, fs.ErrNotExist) {
		return unknown("command_missing", "nft is not installed, so what the firewall does with each port is not known")
	}
	if err != nil {
		return collector.Result{}, err
	}
	rs, err := parse(out.Stdout)
	if out.ExitCode != 0 || err != nil {
		return unknown("unsupported_output", "nft did not give its rules as JSON, so what the firewall does with each port is not known")
	}
	docker := firewall.DockerPublishes(ctx, in)
	v4, v6 := rs.firewall("ipv4", docker, in.Known), rs.firewall("ipv6", docker, in.Known)
	return firewall.Finish(ctx, in, v4, v6, rs.filtersForwarded() || !rs.redirects()), nil
}

type chain struct {
	Family, Table, Name, Type, Hook, Policy string
	rules                                   [][]map[string]json.RawMessage
}

type ruleset []*chain

func parse(data []byte) (ruleset, error) {
	var doc struct {
		Nftables []struct {
			Chain *chain
			Rule  *struct {
				Family, Table, Chain string
				Expr                 []map[string]json.RawMessage
			}
		}
	}
	if err := json.Unmarshal(data, &doc); err != nil || doc.Nftables == nil {
		return nil, errors.New("not a ruleset") // the error could quote it
	}
	var rs ruleset
	byName := map[[3]string]*chain{}
	for _, item := range doc.Nftables {
		if c := item.Chain; c != nil {
			rs = append(rs, c)
			byName[[3]string{c.Family, c.Table, c.Name}] = c
		}
		if r := item.Rule; r != nil {
			c := byName[[3]string{r.Family, r.Table, r.Chain}]
			if c == nil {
				return nil, errors.New("a rule without its chain")
			}
			c.rules = append(c.rules, r.Expr)
		}
	}
	return rs, nil
}

// bans are tables that only stop the addresses that misbehave.
var bans = []string{"f2b-table", "crowdsec", "crowdsec6"}

// firewall describes what enters the machine by one version of IP. A packet goes
// through each chain, and any can drop it: only one may have something to say.
func (rs ruleset) firewall(family string, docker bool, known []fact.Fact) fact.Firewall {
	f := fact.Firewall{Tool: "nftables", Family: family, Active: true, Incoming: "allow"}
	deciding := 0
	for _, c := range rs {
		applies := c.Family == "inet" || c.Family == map[string]string{"ipv4": "ip", "ipv6": "ip6"}[family] || c.Family == "netdev"
		if !applies || slices.Contains(bans, c.Table) {
			continue
		}
		var rules []fact.FirewallRule
		understood := true
		for _, expr := range c.rules {
			if c.Hook == "prerouting" && forContainers(expr, known) {
				continue
			}
			more, kind := translate(expr, family)
			understood = understood && kind != firewall.UnknownRule
			rules = append(rules, more...)
		}
		switch c.Hook {
		case "input":
			if understood && len(rules) == 0 && c.Policy != "drop" {
				continue
			}
			deciding++
			f.Rules = rules
			if c.Policy == "drop" {
				f.Incoming = "deny"
			}
			f.Incomplete = f.Incomplete || !understood || deciding > 1
		case "prerouting", "ingress":
			if docker && c.Type == "nat" && c.onlyJumpsTo("DOCKER") {
				continue
			}
			f.Incomplete = f.Incomplete || !understood || len(rules) > 0 || c.Policy == "drop"
		}
	}
	return f
}

// forContainers recognises rules that Docker adds to protect containers.
func forContainers(expr []map[string]json.RawMessage, known []fact.Fact) bool {
	return slices.ContainsFunc(expr, func(e map[string]json.RawMessage) bool {
		var m match
		if e["match"] == nil || json.Unmarshal(e["match"], &m) != nil || m.Op != "==" || m.field() != "ip daddr" {
			return false
		}
		values := m.values()
		return len(values) == 1 && firewall.ForContainers(known, values[0])
	})
}

// redirects tells whether the rules of Docker are there. Loading other rules can
// remove them, and iptables-legacy hides them from nft.
func (rs ruleset) redirects() bool {
	return slices.ContainsFunc(rs, func(c *chain) bool {
		return c.Family == "ip" && c.Type == "nat" && c.Hook == "prerouting" && len(c.rules) > 0 && c.onlyJumpsTo("DOCKER")
	})
}

// filtersForwarded tells whether something else than Docker looks at what the
// machine forwards, such as the ports that containers publish.
func (rs ruleset) filtersForwarded() bool {
	return slices.ContainsFunc(rs, func(c *chain) bool {
		if c.Family != "ip" && c.Family != "inet" {
			return false
		}
		if c.Name == "DOCKER-USER" {
			return slices.ContainsFunc(c.rules, func(expr []map[string]json.RawMessage) bool {
				return slices.ContainsFunc(expr, func(e map[string]json.RawMessage) bool {
					return e["counter"] == nil && !has(e, "return")
				})
			})
		}
		// Docker, or iptables for it, has its own chain there.
		dockers := c.Name == "FORWARD" && c.Table == "filter" && c.Family == "ip" && slices.ContainsFunc(rs, func(o *chain) bool {
			return o.Family == c.Family && o.Table == c.Table && o.Name == "DOCKER"
		})
		return c.Hook == "forward" && !dockers && !slices.Contains(bans, c.Table) && (c.Policy == "drop" || len(c.rules) > 0)
	})
}

func (c *chain) onlyJumpsTo(target string) bool {
	return !slices.ContainsFunc(c.rules, func(expr []map[string]json.RawMessage) bool {
		return !slices.ContainsFunc(expr, func(e map[string]json.RawMessage) bool {
			var to struct{ Target string }
			return has(e, "jump") && json.Unmarshal(e["jump"], &to) == nil && to.Target == target
		})
	})
}

// has is for statements such as {"accept": null}.
func has(e map[string]json.RawMessage, name string) bool { _, ok := e[name]; return ok }

// maxExpanded limits the rules that one with several lists becomes.
const maxExpanded = 64

// translate reads one rule. A list of addresses gives several rules.
func translate(expr []map[string]json.RawMessage, family string) (rules []fact.FirewallRule, kind firewall.RuleKind) {
	protocols, from, to, interfaces := []string{""}, []string{""}, []string{""}, []string{""}
	ports, sourcePorts, action := "", "", ""
	limited := false
	// What is read before something unknown can already exclude the rule.
	unknown := false
	for _, e := range expr {
		for name, value := range e { // there is one
			switch name {
			case "counter", "log":
			case "limit":
				var l struct{ Inv bool }
				unknown = unknown || json.Unmarshal(value, &l) != nil || l.Inv
				limited = true
			case "accept":
				action = "allow"
			case "drop":
				action = "deny"
			case "reject":
				action = "reject"
			case "vmap":
				if !onlyEstablished(value) {
					unknown = true
				}
			case "match":
				var m match
				if json.Unmarshal(value, &m) != nil {
					unknown = true
					continue
				}
				field, values := m.field(), m.values()
				if m.Op != "==" && m.Op != "in" || values == nil {
					unknown = true
					continue
				}
				switch field {
				case "ct state":
					if !slices.Contains(values, "new") {
						return nil, firewall.IrrelevantRule
					}
				case "meta nfproto":
					if !slices.Contains(values, family) {
						return nil, firewall.IrrelevantRule
					}
				case "meta iif", "meta iifname":
					interfaces = values
				case "meta l4proto", "ip protocol", "ip6 nexthdr":
					protocols = slices.DeleteFunc(values, func(p string) bool { return p == "icmp" || p == "ipv6-icmp" || p == "icmpv6" })
					if len(protocols) == 0 {
						return nil, firewall.IrrelevantRule
					}
				case "icmp type", "icmp code", "icmpv6 type", "icmpv6 code":
					return nil, firewall.IrrelevantRule
				case "tcp dport", "udp dport", "th dport":
					ports = strings.Join(values, ",")
				case "tcp sport", "udp sport", "th sport":
					sourcePorts = strings.Join(values, ",")
				case "ip saddr", "ip6 saddr":
					from = values
				case "ip daddr", "ip6 daddr":
					to = values
				default:
					unknown = true
				}
				switch header, _, _ := strings.Cut(field, " "); {
				case header == "tcp" || header == "udp":
					protocols = []string{header}
				case header == "ip" && family == "ipv6", header == "ip6" && family == "ipv4":
					return nil, firewall.IrrelevantRule
				}
			default:
				unknown = true
			}
		}
	}
	switch {
	case unknown:
		return nil, firewall.UnknownRule
	case action == "" || slices.Equal(interfaces, []string{"lo"}) && action == "allow":
		return nil, firewall.IrrelevantRule
	case limited && action != "allow":
		return nil, firewall.UnknownRule
	case limited:
		action = "limit"
	}
	if len(protocols)*len(from)*len(to)*len(interfaces) > maxExpanded {
		return nil, firewall.UnknownRule
	}
	for _, protocol := range protocols {
		for _, iface := range interfaces {
			for _, source := range from {
				for _, destination := range to {
					r, ok := firewall.Check(fact.FirewallRule{
						Action: action, Protocol: protocol, Ports: ports, SourcePorts: sourcePorts, From: source, To: destination, Interface: iface,
					})
					if !ok || strings.HasSuffix(iface, "+") {
						return nil, firewall.UnknownRule
					}
					rules = append(rules, r)
				}
			}
		}
	}
	return rules, firewall.SimpleRule
}

type match struct {
	Op    string
	Left  map[string]json.RawMessage
	Right json.RawMessage
}

// field returns "tcp dport", "meta iif", "ct state"..., or "" for anything else.
func (m match) field() string {
	if len(m.Left) != 1 {
		return ""
	}
	for kind, value := range m.Left {
		var v struct{ Protocol, Field, Key string }
		if json.Unmarshal(value, &v) != nil {
			return ""
		}
		switch kind {
		case "payload":
			return v.Protocol + " " + v.Field
		case "meta", "ct":
			return kind + " " + v.Key
		}
	}
	return ""
}

// values returns what a field is compared with, or nil if it is not a plain list.
func (m match) values() (all []string) {
	var set struct{ Set []json.RawMessage }
	items := []json.RawMessage{m.Right}
	if list := []json.RawMessage(nil); json.Unmarshal(m.Right, &list) == nil {
		items = list
	} else if json.Unmarshal(m.Right, &set) == nil && set.Set != nil {
		items = set.Set
	}
	for _, item := range items {
		s, ok := scalar(item)
		if !ok {
			return nil
		}
		all = append(all, s)
	}
	return all
}

func scalar(item json.RawMessage) (string, bool) {
	var s string
	var n uint32
	var o struct {
		Prefix *struct {
			Addr string
			Len  int
		}
		Range []uint32 // of ports: those of addresses are not understood
	}
	switch {
	case string(item) == "null":
		return "", false
	case json.Unmarshal(item, &s) == nil:
		return s, s != "" && s[0] != '@' // a named set
	case json.Unmarshal(item, &n) == nil:
		return strconv.Itoa(int(n)), true
	case json.Unmarshal(item, &o) != nil:
		return "", false
	case o.Prefix != nil:
		return fmt.Sprintf("%s/%d", o.Prefix.Addr, o.Prefix.Len), true
	case len(o.Range) == 2:
		return fmt.Sprintf("%d:%d", o.Range[0], o.Range[1]), true
	}
	return "", false
}

// onlyEstablished recognises "ct state vmap { established : accept, invalid : drop }",
// which says nothing about new connections.
func onlyEstablished(value json.RawMessage) bool {
	var v struct {
		Key  struct{ Ct struct{ Key string } }
		Data struct{ Set [][]json.RawMessage }
	}
	if json.Unmarshal(value, &v) != nil || v.Key.Ct.Key != "state" || len(v.Data.Set) == 0 {
		return false
	}
	return !slices.ContainsFunc(v.Data.Set, func(pair []json.RawMessage) bool {
		if len(pair) == 0 {
			return true
		}
		state, ok := scalar(pair[0])
		return !ok || state == "new"
	})
}
