// Package varnish reads the backends of the Varnish cache.
package varnish

import (
	"context"
	"errors"
	"path"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "varnish", Summary: "Backends of the Varnish cache", Phase: collector.Service}
}

// Collect only finds where Varnish gets its content. Which domain goes where is
// decided by code.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	return proxy.Collect(ctx, in, func(ctx context.Context, p *proxy.Proxy) error {
		main, err := p.ReadFirst(ctx, "/etc/varnish/default.vcl")
		if err != nil {
			return err
		}
		ok := read(ctx, p, main.Data, 0)
		if !ok {
			return errSyntax
		}
		return nil
	}, "varnishd")
}

var errSyntax = errors.New("syntax error")

func read(ctx context.Context, p *proxy.Proxy, data []byte, depth int) bool {
	backends, includes, ok := parse(string(data))
	for _, b := range backends {
		if p.Full() {
			return ok
		}
		address := b["path"]
		if address == "" {
			port := b["port"]
			if port == "" || port == "http" {
				port = "80"
			}
			address = b["host"] + ":" + port
			if strings.Contains(b["host"], ":") {
				address = "[" + b["host"] + "]:" + port
			}
		}
		if e, ok := p.Upstream(address, 0); ok {
			p.Add(fact.Route{Upstreams: []fact.Endpoint{e}})
		}
	}
	for _, name := range includes {
		if !path.IsAbs(name) {
			name = path.Join("/etc/varnish", name)
		}
		for _, f := range p.Include(ctx, name, depth, false) {
			ok = read(ctx, p, f.Data, depth+1) && ok
		}
	}
	return ok
}

// parse returns the host, port and path of each backend, and the files that are
// included. Everything else is skipped, such as the headers of probes.
func parse(s string) (backends []map[string]string, includes []string, ok bool) {
	t := tokens{rest: s}
	var before string
	for {
		word := t.next()
		switch {
		case word == "":
			return backends, includes, !t.failed
		case before == "include" && word[0] == '"':
			includes = append(includes, word[1:])
		case before == "backend":
			// backend name { .host = "x"; .probe = { .url = "/"; } }
			b, depth, key := map[string]string{}, 0, ""
			for {
				w := t.next()
				if w == "" || depth == 0 && w == ";" || w == "none" && depth == 0 {
					break
				}
				if w == "{" {
					depth++
				} else if w == "}" {
					if depth--; depth <= 0 {
						break
					}
				} else if depth == 1 && w[0] == '.' {
					key = w[1:]
				} else if depth == 1 && w[0] == '"' && (key == "host" || key == "port" || key == "path") {
					b[key], key = w[1:], ""
				}
			}
			if b["host"] != "" || b["path"] != "" {
				backends = append(backends, b)
			}
		}
		before = word
	}
}

type tokens struct {
	rest   string
	failed bool
}

// next returns a word, one of { } ; =, or a string after its opening quote. It
// returns "" at the end.
func (t *tokens) next() string {
	for {
		t.rest = strings.TrimLeft(t.rest, " \t\r\n")
		switch {
		case strings.HasPrefix(t.rest, "#"), strings.HasPrefix(t.rest, "//"):
			_, t.rest, _ = strings.Cut(t.rest, "\n")
		case strings.HasPrefix(t.rest, "/*"):
			_, t.rest, _ = strings.Cut(t.rest, "*/")
		case strings.HasPrefix(t.rest, `{"`): // a long string
			_, t.rest, _ = strings.Cut(t.rest, `"}`)
		case t.rest == "":
			return ""
		case t.rest[0] == '"':
			text, rest, ok := strings.Cut(t.rest[1:], `"`)
			t.rest, t.failed = rest, t.failed || !ok
			return `"` + text
		case strings.IndexByte("{};=", t.rest[0]) >= 0:
			word := t.rest[:1]
			t.rest = t.rest[1:]
			return word
		default:
			end := strings.IndexAny(t.rest, " \t\r\n{};=\"")
			if end < 0 {
				end = len(t.rest)
			}
			word := t.rest[:end]
			t.rest = t.rest[end:]
			return word
		}
	}
}
