// Package firewalld reads the zones of firewalld, the firewall of Fedora and Red Hat.
package firewalld

import (
	"context"
	"encoding/xml"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/firewall"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "firewalld", Summary: "firewalld: what its zones let in", Phase: collector.Service}
}

// Collect asks the daemon, which knows in which zone each interface is. The files
// of zones do not say it when NetworkManager decides.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	if !firewall.Loaded(in.Known, "firewalld.service") {
		return collector.Result{}, collector.ErrAbsent
	}
	unknown := func(code, message string) (collector.Result, error) {
		res := collector.Result{Diagnostics: []collector.Diagnostic{{Level: collector.LevelWarning, Code: code, Message: message}}}
		for _, family := range []string{"ipv4", "ipv6"} {
			res.Facts = append(res.Facts, fact.Firewall{Tool: "firewalld", Family: family, Active: true, Incomplete: true})
		}
		return res, nil
	}
	if !in.Host.Info().Elevated {
		return unknown("permission_denied", "only root can ask firewalld for its zones, so what it does with each port is not known; run with --sudo")
	}
	out, err := in.Host.Run(ctx, host.Command{Args: []string{"firewall-cmd", "--list-all-zones"}, Privileged: true})
	if ctx.Err() != nil {
		return collector.Result{}, ctx.Err()
	}
	if errors.Is(err, fs.ErrNotExist) {
		return unknown("command_missing", "firewall-cmd is not installed, so what the firewall does with each port is not known")
	}
	if err != nil {
		return collector.Result{}, err
	}
	zones := parse(string(out.Stdout))
	if out.ExitCode != 0 || len(zones) == 0 {
		return unknown("unsupported_output", "firewalld did not give its zones, so what it does with each port is not known")
	}
	r := reader{ctx: ctx, in: in, services: map[string]service{}}
	conf, err := in.Host.ReadFile(ctx, "/etc/firewalld/firewalld.conf")
	if err != nil {
		r.unsure = true
	}
	r.other("/etc/firewalld/direct.xml")
	r.other("/etc/firewalld/policies/*.xml")
	fallback := setting(string(conf), "DefaultZone")
	v4 := r.firewall("ipv4", zones, fallback)
	v6 := r.firewall("ipv6", zones, fallback)
	if ctx.Err() != nil {
		return collector.Result{}, ctx.Err()
	}
	strict := strings.EqualFold(setting(string(conf), "StrictForwardPorts"), "yes")
	return firewall.Finish(ctx, in, v4, v6, strict), nil
}

func setting(conf, name string) (value string) {
	for line := range strings.Lines(conf) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), name+"="); ok {
			value = strings.TrimSpace(v)
		}
	}
	return value
}

type zone struct {
	name                                 string
	isDefault                            bool
	target                               string
	interfaces, sources, services, ports []string
	other                                bool // rich rules, redirected ports...
}

// parse reads the output of firewall-cmd --list-all-zones: a name at the start of a
// line, then "  key: values". Rich rules and redirected ports are on lines of their
// own.
func parse(s string) (zones []zone) {
	for line := range strings.Lines(s) {
		line = strings.TrimRight(line, "\r\n")
		if line == "" {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			name, state, _ := strings.Cut(line, " ")
			zones = append(zones, zone{name: name, isDefault: strings.Contains(state, "default")})
			continue
		}
		if len(zones) == 0 {
			return nil
		}
		z := &zones[len(zones)-1]
		key, value, ok := strings.Cut(strings.TrimSpace(line), ":")
		values := strings.Fields(value)
		if line[0] == '\t' || !ok {
			z.other = true
			continue
		}
		switch key {
		case "target":
			z.target = strings.TrimSpace(value)
		case "interfaces":
			z.interfaces = values
		case "sources":
			z.sources = values
		case "services":
			z.services = values
		case "ports":
			z.ports = values
		case "protocols", "source-ports", "forward-ports", "rich rules":
			z.other = z.other || len(values) > 0
		}
	}
	return zones
}

type reader struct {
	ctx      context.Context
	in       collector.Input
	services map[string]service
	unsure   bool
}

// other notes files that hold rules out of the zones.
func (r *reader) other(pattern string) {
	files, err := r.in.Host.Glob(r.ctx, pattern)
	// That of Docker is for what goes to containers.
	files = slices.DeleteFunc(files, func(f string) bool { return path.Base(f) == "docker-forwarding.xml" })
	r.unsure = r.unsure || len(files) > 0 || err != nil && !errors.Is(err, fs.ErrNotExist)
}

// firewall puts the zones in the order in which firewalld looks at them: those of
// sources, those of interfaces, then the default one. A packet stays in its zone,
// whose target decides at the end.
func (r *reader) firewall(family string, zones []zone, fallback string) fact.Firewall {
	f := fact.Firewall{Tool: "firewalld", Family: family, Active: true, Incomplete: r.unsure}
	add := func(rule fact.FirewallRule) {
		rule, ok := firewall.Check(rule)
		f.Incomplete = f.Incomplete || !ok
		if address := rule.From + rule.To; ok && (address == "" || strings.Contains(address, ":") == (family == "ipv6")) {
			f.Rules = append(f.Rules, rule)
		}
	}
	enter := func(z zone, from, iface string) {
		f.Incomplete = f.Incomplete || z.other
		for _, o := range r.opened(z) {
			o.Action, o.From, o.Interface = "allow", from, iface
			add(o)
		}
	}
	for _, z := range zones {
		for _, source := range z.sources { // also "ipset:name" and MAC addresses
			enter(z, source, "")
			add(fact.FirewallRule{Action: z.action(), From: source})
		}
	}
	isDefault := func(z zone) bool { return z.isDefault || z.name == fallback }
	for _, z := range zones {
		for _, iface := range z.interfaces {
			if !isDefault(z) {
				enter(z, "", iface)
				add(fact.FirewallRule{Action: z.action(), Interface: iface})
			}
		}
	}
	for _, z := range zones {
		if isDefault(z) {
			enter(z, "", "")
			f.Incoming = z.action()
		}
	}
	f.Incomplete = f.Incomplete || r.unsure || f.Incoming == ""
	return f
}

// action returns "" for a target that is not known, which is not a valid rule.
func (z zone) action() string {
	return map[string]string{"default": "reject", "%%REJECT%%": "reject", "DROP": "deny", "ACCEPT": "allow"}[z.target]
}

func (r *reader) opened(z zone) (rules []fact.FirewallRule) {
	for _, p := range z.ports {
		port, protocol, _ := strings.Cut(p, "/")
		rules = append(rules, fact.FirewallRule{Ports: strings.Replace(port, "-", ":", 1), Protocol: protocol})
	}
	for _, name := range z.services {
		rules = append(rules, r.service(name, 0)...)
	}
	return rules
}

type service struct {
	Ports []struct {
		Port     string `xml:"port,attr"`
		Protocol string `xml:"protocol,attr"`
	} `xml:"port"`
	SourcePorts []struct{} `xml:"source-port"`
	Destination struct {
		IPv4 string `xml:"ipv4,attr"`
		IPv6 string `xml:"ipv6,attr"`
	} `xml:"destination"`
	Includes []struct {
		Service string `xml:"service,attr"`
	} `xml:"include"`
}

var serviceName = regexp.MustCompile(`^\w[\w.+-]*$`)

// service returns the ports of a service, such as "ssh". Files in /etc replace those
// of the package.
func (r *reader) service(name string, depth int) (rules []fact.FirewallRule) {
	if !serviceName.MatchString(name) || depth > 4 {
		r.unsure = true
		return nil
	}
	s, known := r.services[name]
	if !known {
		data, err := r.in.Host.ReadFile(r.ctx, "/etc/firewalld/services/"+name+".xml")
		if errors.Is(err, fs.ErrNotExist) {
			data, err = r.in.Host.ReadFile(r.ctx, "/usr/lib/firewalld/services/"+name+".xml")
		}
		if err != nil || xml.Unmarshal(data, &s) != nil {
			s = service{SourcePorts: []struct{}{{}}} // the same as one that is not understood
		}
		r.services[name] = s
	}
	r.unsure = r.unsure || len(s.SourcePorts) > 0
	to := []string{s.Destination.IPv4, s.Destination.IPv6}
	if to[0]+to[1] == "" {
		to = to[:1]
	}
	for _, p := range s.Ports {
		if p.Port == "" {
			continue // a protocol without ports
		}
		for _, address := range to {
			if address != "" || len(to) == 1 {
				rules = append(rules, fact.FirewallRule{Ports: strings.Replace(p.Port, "-", ":", 1), Protocol: p.Protocol, To: address})
			}
		}
	}
	for _, i := range s.Includes[:min(len(s.Includes), 20)] {
		if len(rules) > firewall.MaxRules {
			r.unsure = true
			break
		}
		rules = append(rules, r.service(i.Service, depth+1)...)
	}
	return rules
}
