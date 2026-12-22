// Package iptables reads the rules that iptables loads when the machine starts.
package iptables

import (
	"context"
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "iptables", Summary: "iptables firewall: the rules that its service loads", Phase: collector.Service}
}

// Collect reads files: iptables-save loads modules of the kernel.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	v4 := fact.Firewall{Tool: "iptables", Family: "ipv4", Active: true}
	v6 := fact.Firewall{Tool: "iptables", Family: "ipv6", Active: true}
	r := reader{ctx: ctx, in: in}
	switch {
	case collector.Loaded(in.Known, "netfilter-persistent.service"): // Debian
		r.fill(&v4, "/etc/iptables/rules.v4", true)
		r.fill(&v6, "/etc/iptables/rules.v6", true)
	case collector.Loaded(in.Known, "iptables.service"): // Red Hat, then Arch
		r.fill(&v4, "/etc/sysconfig/iptables", true, "/etc/iptables/iptables.rules")
		r.fill(&v6, "/etc/sysconfig/ip6tables", collector.Loaded(in.Known, "ip6tables.service"), "/etc/iptables/ip6tables.rules")
	default:
		return collector.Result{}, collector.ErrAbsent
	}
	if ctx.Err() != nil {
		return collector.Result{}, ctx.Err()
	}
	res := collector.FirewallResult(ctx, in, v4, v6, r.docker)
	if r.denied {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "permission_denied", Message: "the rules are only readable by root; run with --sudo",
		})
	}
	return res, nil
}

type reader struct {
	ctx    context.Context
	in     collector.Input
	docker bool // there are rules for the ports that it publishes
	denied bool
}

// fill reads the first file that exists. Without one, or if nothing loads it,
// something else may have set rules.
func (r *reader) fill(f *fact.Firewall, file string, loaded bool, others ...string) {
	f.Incomplete = true
	if !loaded {
		return
	}
	for _, name := range append([]string{file}, others...) {
		data, err := r.in.Host.ReadFile(r.ctx, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		r.denied = r.denied || errors.Is(err, fs.ErrPermission)
		if err == nil {
			p := parse(string(data))
			f.Rules, f.Incoming, f.Incomplete = p.rules, p.incoming, p.unknown
			r.docker = r.docker || p.docker
		}
		return
	}
}

type parsed struct {
	rules    []fact.FirewallRule
	incoming string
	unknown  bool // something else can decide
	docker   bool
}

// word is a part of a line: iptables-save only quotes free text.
var word = regexp.MustCompile(`"(?:[^"\\]|\\.)*"|\S+`)

// parse reads the format of iptables-save. A machine without rules accepts all.
func parse(s string) parsed {
	p := parsed{incoming: "allow"}
	table := ""
	for line := range strings.Lines(s) {
		f := word.FindAllString(strings.TrimSpace(line), -1)
		switch {
		case len(f) == 0 || f[0][0] == '#' || f[0] == "COMMIT":
			continue
		case f[0][0] == '*':
			table = f[0][1:]
			continue
		case f[0][0] == ':':
			drops := len(f) > 1 && f[1] == "DROP"
			switch {
			case table == "filter" && f[0] == ":INPUT" && drops:
				p.incoming = "deny"
			case drops && f[0] != ":FORWARD" && f[0] != ":OUTPUT":
				p.unknown = true
			}
			continue
		}
		if strings.HasPrefix(f[0], "[") { // counters
			f = f[1:]
		}
		if len(f) < 3 || f[0] != "-A" {
			p.unknown = true
			continue
		}
		name, options := f[1], f[2:]
		target := ""
		for i, o := range options[:len(options)-1] {
			if o == "-j" || o == "-g" {
				target = options[i+1]
			}
		}
		switch {
		case table == "filter" && name == "INPUT":
			r, kind := collector.ParseIptables(options)
			if kind == collector.SimpleRule {
				p.rules = append(p.rules, r)
			}
			p.unknown = p.unknown || kind == collector.UnknownRule
		case table == "filter" && name == "DOCKER-USER":
			p.docker = p.docker || target != "RETURN"
		case table == "filter": // only matters if INPUT jumps there, which is unknown
		case name == "PREROUTING" && target == "DOCKER", name == "OUTPUT", name == "POSTROUTING", name == "FORWARD":
		case name == "PREROUTING" || name == "INPUT":
			// Redirecting changes which port the rules see. Docker protects the
			// addresses of its containers in the table raw.
			_, kind := collector.ParseIptables(options)
			protects := table == "raw" && len(options) >= 7 && options[0] == "-d" && options[2] == "!" && options[3] == "-i" && target == "DROP"
			p.unknown = p.unknown || kind != collector.IrrelevantRule && !protects
		}
	}
	return p
}
