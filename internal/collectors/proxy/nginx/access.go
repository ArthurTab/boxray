package nginx

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
)

// access is what "allow" and "deny" say in a block. A block that has none of its own
// takes those of the block around it.
type access struct {
	from []string // see fact.Route.From
	any  bool     // "satisfy any": a password is enough
	// named is set when those who are refused may get a location such as "@login".
	named bool
	// forged is set when visitors can tell their address themselves.
	forged bool
	// jumps is set when a rewrite can lead to a location that is internal.
	jumps bool
}

func (a access) within(ds []directive) access {
	var rules []directive
	for _, d := range ds {
		switch d.name {
		case "allow", "deny":
			rules = append(rules, d)
		case "satisfy":
			a.any = slices.Equal(d.args, []string{"any"})
		case "set_real_ip_from":
			a.forged = a.forged || !few(d.args)
		case "rewrite":
			a.jumps = true
		case "error_page":
			a.named = a.named || slices.Contains(d.args, "403") && strings.HasPrefix(d.args[len(d.args)-1], "@")
		}
	}
	if len(rules) > 0 {
		a.from = sources(rules)
	}
	return a
}

// sources follows rules in order, of which the first that matches decides. Those
// that refuse a few are ignored.
func sources(rules []directive) []string {
	allowed := []string{}
	for _, r := range rules {
		if len(r.args) != 1 {
			return nil
		}
		who := r.args[0]
		switch {
		case r.name == "deny" && who == "all":
			return collector.Sources(allowed)
		case r.name == "allow":
			// "all" is not an address. Nor is "unix:", behind which anyone can be.
			allowed = append(allowed, who)
		}
	}
	return nil
}

// server returns who gets something from a server block, wherever in it.
func (a access) server(ds []directive) []string {
	a = a.around(ds)
	return a.gets(ds)
}

func (a access) gets(ds []directive) []string {
	a = a.within(ds)
	if redirects, answers := returns(ds); answers {
		return nil // before the rules are looked at
	} else if redirects {
		return []string{}
	}
	from, whole := []string{}, false
	for _, d := range ds {
		switch d.name {
		case "location":
			if len(d.args) == 0 || strings.Contains(d.args[len(d.args)-1], "/.well-known/acme-challenge") {
				continue // where certificates are asked for has to be open
			}
			// Visitors do not get there by themselves.
			if strings.HasPrefix(d.args[0], "@") && !a.named || isInternal(d.block) && !a.jumps && !serves(d.block) {
				continue
			}
			whole = whole || slices.Equal(d.args, []string{"/"}) || slices.Equal(d.args, []string{"^~", "/"})
		case "limit_except":
		default:
			continue
		}
		from = collector.EitherSources(from, a.gets(d.block))
	}
	if !whole {
		own := a.from
		if a.any || a.forged {
			own = nil
		}
		from = collector.EitherSources(from, own)
	}
	return from
}

// returns tells what a block does before it looks at who asks: it can send everyone
// elsewhere, or answer.
func returns(ds []directive) (redirects, answers bool) {
	skipped := false // what follows may not be reached
	for _, d := range ds {
		switch {
		case d.name == "rewrite", d.name == "break":
			skipped = true
		case strings.HasPrefix(d.name, "rewrite_by_lua"), strings.HasPrefix(d.name, "server_rewrite_by_lua"):
			return false, true
		case d.name == "if":
			if _, answers := returns(d.block); answers {
				return false, true
			}
			skipped = skipped || slices.ContainsFunc(d.block, func(d directive) bool { return d.name == "rewrite" || d.name == "break" })
		case d.name == "return" && !redirects: // the first ends the request
			if !leaves(d.args) {
				return false, true
			}
			redirects = !skipped
		}
	}
	return redirects, false
}

// leaves tells whether "return" gives nothing but a redirection or an error.
func leaves(args []string) bool {
	if len(args) == 0 {
		return false
	}
	if code, err := strconv.Atoi(args[0]); err == nil {
		return code >= 300
	}
	return len(args) == 1 && (strings.HasPrefix(args[0], "http://") || strings.HasPrefix(args[0], "https://") || strings.HasPrefix(args[0], "$scheme://"))
}

// around adds what any block of a server says about all of them.
func (a access) around(ds []directive) access {
	for _, d := range ds {
		all := access{}.within([]directive{d}).around(d.block)
		a.named, a.jumps = a.named || all.named, a.jumps || all.jumps
	}
	return a
}

func isInternal(ds []directive) bool {
	return slices.ContainsFunc(ds, func(d directive) bool { return d.name == "internal" })
}

// serves tells whether a block asks a program, and does not only give a file such as
// an error page.
func serves(ds []directive) bool {
	return slices.ContainsFunc(ds, func(d directive) bool {
		return strings.HasSuffix(d.name, "_pass") || strings.HasPrefix(d.name, "content_by_lua") || serves(d.block)
	})
}

// few tells whether addresses that nginx believes about visitors are those of proxies,
// and not of nearly anyone.
func few(args []string) bool {
	return len(args) == 1 && collector.FewSources(args)
}
