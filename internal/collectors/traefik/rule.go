package traefik

import (
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
)

// parseRule returns the hosts and the path of a rule such as
//
//	(Host(`a.example.com`) || Host(`b.example.com`)) && PathPrefix(`/api`)
//
// No hosts mean any. ok is false for a rule that is not understood. Other
// matchers are ignored: some compare headers with a secret.
func parseRule(rule string, p *collector.Proxy) (hosts []string, path string, ok bool) {
	r := ruleParser{rest: rule, proxy: p}
	hosts = r.or(0)
	r.space()
	if r.failed || r.rest != "" {
		p.Unresolved()
		return nil, "", false
	}
	if len(r.paths) == 1 {
		path = r.paths[0]
	}
	slices.Sort(hosts)
	return slices.Compact(hosts), path, true
}

type ruleParser struct {
	rest    string
	proxy   *collector.Proxy
	paths   []string
	negated bool
	failed  bool
}

func (r *ruleParser) space() { r.rest = strings.TrimLeft(r.rest, " \t\r\n") }

func (r *ruleParser) take(token string) bool {
	r.space()
	rest, ok := strings.CutPrefix(r.rest, token)
	if ok {
		r.rest = rest
	}
	return ok
}

// or keeps the hosts of all sides, even when one accepts any host: they are still
// domains of this proxy.
func (r *ruleParser) or(depth int) []string {
	hosts := r.and(depth)
	for !r.failed && r.take("||") {
		hosts = append(hosts, r.and(depth)...)
	}
	return hosts
}

func (r *ruleParser) and(depth int) []string {
	hosts := r.factor(depth)
	for !r.failed && r.take("&&") {
		more := r.factor(depth)
		switch {
		case len(hosts) == 0:
			hosts = more
		case len(more) > 0:
			known := map[string]bool{}
			for _, h := range more {
				known[h] = true
			}
			hosts = slices.DeleteFunc(hosts, func(h string) bool { return !known[h] })
		}
	}
	return hosts
}

func (r *ruleParser) factor(depth int) []string {
	if depth > 50 {
		r.failed = true
		return nil
	}
	if r.take("!") {
		before := r.negated
		r.negated = true
		r.factor(depth + 1)
		r.negated = before
		return nil
	}
	if r.take("(") {
		hosts := r.or(depth + 1)
		r.failed = r.failed || !r.take(")")
		return hosts
	}

	r.space()
	name, rest, ok := strings.Cut(r.rest, "(")
	if !ok || strings.ContainsAny(name, "`\"'|&!)") {
		r.failed = true
		return nil
	}
	r.rest = rest
	var args []string
	for !r.take(")") {
		r.space()
		if r.rest == "" || !strings.Contains("`\"'", r.rest[:1]) {
			r.failed = true
			return nil
		}
		arg, rest, ok := strings.Cut(r.rest[1:], r.rest[:1])
		if !ok {
			r.failed = true
			return nil
		}
		args, r.rest = append(args, arg), rest
		r.take(",")
	}
	if r.negated {
		return nil
	}
	var hosts []string
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "host", "hostsni":
		for _, a := range args {
			if a == "*" {
				continue
			}
			if h, ok := r.proxy.Host(a); ok {
				hosts = append(hosts, h)
			}
		}
	case "hostregexp", "hostsniregexp":
		r.proxy.Unresolved()
	case "path", "pathprefix":
		r.paths = append(r.paths, args...)
	}
	return hosts
}
