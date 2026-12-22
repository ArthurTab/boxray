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
}

func (a access) within(ds []directive) access {
	var rules []directive
	for _, d := range ds {
		switch d.name {
		case "allow", "deny":
			rules = append(rules, d)
		case "satisfy":
			a.any = slices.Equal(d.args, []string{"any"})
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
		case r.name == "allow" && who == "unix:":
			// only programs of the machine
		case r.name == "allow":
			allowed = append(allowed, who) // "all" is not an address
		}
	}
	return nil
}

// server returns who gets something from a server block, wherever in it.
func (a access) server(ds []directive) []string {
	a.named = a.named || refusesToNamed(ds)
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
			if strings.HasPrefix(d.args[0], "@") && !a.named || slices.ContainsFunc(d.block, func(d directive) bool { return d.name == "internal" }) {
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
		if a.any {
			own = nil
		}
		from = collector.EitherSources(from, own)
	}
	return from
}

// returns tells what a block does before it looks at who asks: it can send everyone
// elsewhere, or answer.
func returns(ds []directive) (redirects, answers bool) {
	for _, d := range ds {
		switch {
		case strings.HasPrefix(d.name, "rewrite_by_lua"), strings.HasPrefix(d.name, "server_rewrite_by_lua"):
			return false, true
		case d.name == "if":
			if _, answers := returns(d.block); answers {
				return false, true
			}
		case d.name == "return" && !redirects: // the first ends the request
			if !leaves(d.args) {
				return false, true
			}
			redirects = true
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

// refusesToNamed looks for access.named in all blocks.
func refusesToNamed(ds []directive) bool {
	return slices.ContainsFunc(ds, func(d directive) bool {
		return access{}.within([]directive{d}).named || refusesToNamed(d.block)
	})
}
