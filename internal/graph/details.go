package graph

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/ArthurTab/boxray/internal/fact"
)

// set adds an attribute to a node.
func (n *Node) set(name, value string) {
	if n.Attributes == nil {
		n.Attributes = map[string]string{}
	}
	n.Attributes[name] = value
}

func (b *builder) addGuests() {
	for _, g := range b.guests {
		n := b.guest(g.Type + "/" + g.ID)
		n.Name, n.State = g.Name, g.State
		n.set("type", g.Type)
		n.set("managed_by", g.Tool)
	}
}

// app returns what a process manager calls a process, or one of its ancestors: an
// application often starts others.
func (b *builder) app(p fact.Process) (a fact.App, ok bool) {
	for range len(b.processes) {
		if a, ok = b.apps[p.PID]; ok {
			return a, true
		}
		if p, ok = b.processes[p.PPID]; !ok {
			break
		}
	}
	return a, false
}

func (b *builder) appNode(a fact.App) *Node {
	n := b.node("process", a.By+"/"+a.User+"/"+a.Name, a.Name)
	n.State = "running"
	n.set("managed_by", a.By)
	return n
}

// addApps shows them even when they neither listen nor connect.
func (b *builder) addApps() {
	for pid := range b.apps {
		b.owner(pid, true)
	}
}

// known are the details that become attributes, under the same name.
var known = []fact.DetailName{
	fact.Jails, fact.Collections, fact.Peers, fact.Shares, fact.Backup, fact.DDNS, fact.RootLogin, fact.PasswordLogin,
}

func (b *builder) addDetails() {
	values := map[*Node]map[fact.DetailName][]string{}
	for _, d := range b.details {
		n := b.ref(d.fact.At)
		if n == nil || len(d.fact.Values) == 0 || !slices.Contains(known, d.fact.Name) {
			continue
		}
		if values[n] == nil {
			values[n] = map[fact.DetailName][]string{}
		}
		all := append(values[n][d.fact.Name], d.fact.Values...)
		slices.Sort(all)
		all = slices.Compact(all)
		values[n][d.fact.Name] = all
		n.set(string(d.fact.Name), strings.Join(all, ","))
	}
}

// addCertificates tells until when the certificate of a domain is valid. It has to
// be one that is known: a certificate alone is not a site. A tunnel answers with
// its own instead.
func (b *builder) addCertificates() {
	for _, n := range b.nodes {
		if n.Kind != "domain" || n.Attributes["through"] != "" {
			continue
		}
		var best fact.Certificate
		found, exact := false, false
		for _, c := range b.certificates {
			same, covers := false, false
			for _, name := range c.Names {
				same = same || strings.EqualFold(name, n.Name)
				covers = covers || same || isUnder(n.Name, name)
			}
			if !covers {
				continue
			}
			if c.User == "" && c.NotAfter.After(n.CertifiedUntil) {
				n.CertifiedUntil = c.NotAfter
			}
			if !found || cmp.Or(
				cmp.Compare(rank(c), rank(best)),
				boolToInt(exact)-boolToInt(same),
				best.NotAfter.Compare(c.NotAfter),
				cmp.Compare(c.Tool, best.Tool),
			) < 0 {
				best, found, exact = c, true, same
			}
		}
		if best.NotAfter.IsZero() {
			continue
		}
		if !best.NotBefore.IsZero() {
			n.set("certificate_issued", best.NotBefore.UTC().Format(time.RFC3339))
		}
		n.set("certificate_expires", best.NotAfter.UTC().Format(time.RFC3339))
		n.set("certificate_by", best.Tool)
	}
}

// rank says who wrote a certificate, the most trusted first. What others can write
// never replaces what root has.
func rank(c fact.Certificate) int {
	switch {
	case c.User != "":
		return 2
	case c.Isolated:
		return 1
	}
	return 0
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// isUnder tells whether a wildcard such as "*.example.com" covers a name. The star
// is exactly one label.
func isUnder(name, wildcard string) bool {
	_, parent, ok := strings.Cut(name, ".")
	return ok && strings.EqualFold("*."+parent, wildcard)
}

// routeToSocket links a proxy to what listens on a Unix socket. Both must see the
// same files. A socket that nothing known holds is not an error: the collector of
// the proxy says how many there are.
func (b *builder) routeToSocket(proxy *Node, r sourced[fact.Route], path string) {
	container := func(ref fact.Ref) string {
		if ref.Kind == fact.RefContainer {
			return ref.ID
		}
		return ""
	}
	for _, s := range b.unixSockets {
		if s.Path != path || container(s.At) != container(r.fact.By) {
			continue
		}
		if n := b.ref(s.At); n != nil {
			b.route(proxy, n, r, "unix:"+path)
		}
	}
}
