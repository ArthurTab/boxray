package caddy

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

// matcher is a set of conditions, all of which must be met.
type matcher struct {
	Host, Path []string
	from       []string // the only ones that it accepts, as in fact.Route.From
	except     []string // it accepts all but these, and has no other condition
	wrong      bool     // a value has another type than expected
}

// UnmarshalJSON finds conditions by name, to notice those that are not known. It never
// fails, as that would stop the decoding of all that follows.
func (m *matcher) UnmarshalJSON(data []byte) error {
	conditions := map[string]json.RawMessage{}
	m.wrong = json.Unmarshal(data, &conditions) != nil
	for name, value := range conditions {
		var into any
		switch name {
		case "host":
			into = &m.Host
		case "path":
			into = &m.Path
		case "remote_ip", "client_ip":
			m.from = ranges(value)
			continue
		case "not":
			var not []map[string]json.RawMessage
			if json.Unmarshal(value, &not) == nil && len(conditions) == 1 && len(not) == 1 && len(not[0]) == 1 {
				for name, value := range not[0] {
					if name == "remote_ip" || name == "client_ip" {
						m.except = ranges(value)
					}
				}
			}
			continue
		default:
			continue
		}
		m.wrong = json.Unmarshal(value, into) != nil || m.wrong
	}
	return nil
}

func ranges(data []byte) []string {
	var c struct {
		Ranges    []string `json:"ranges"`
		Forwarded bool     `json:"forwarded"` // believes what the visitor says
	}
	if json.Unmarshal(data, &c) != nil || len(c.Ranges) == 0 || c.Forwarded {
		return nil
	}
	return collector.Sources(c.Ranges)
}

// within returns who gets past matchers, which are alternatives, among those in from.
func within(matchers []matcher, from []string) []string {
	if len(matchers) == 0 || from != nil && len(from) == 0 {
		return from
	}
	some := []string{}
	for _, m := range matchers {
		some = collector.EitherSources(some, m.from)
	}
	if some == nil {
		return from
	}
	return some
}

// guard returns the only ones that a route lets go on to those after it, when it
// refuses all others, as in "@others not remote_ip 10.8.0.0/24" and "abort @others".
func (r route) guard() []string {
	if len(r.Match) != 1 || r.Match[0].except == nil || !refuses(r.Handle) {
		return nil
	}
	return r.Match[0].except
}

// helpers are handlers that give nothing by themselves.
var helpers = []string{
	"authentication", "copy_response_headers", "encode", "headers", "intercept", "log_append", "map", "push", "request_body",
	"rewrite", "templates", "tracing", "vars",
}

// refuses tells whether handlers always end the request without giving anything.
func refuses(handlers []handler) bool {
	for _, h := range handlers {
		switch {
		case h.Handler == "error" || h.refuses():
			return true
		case h.Handler == "subroute":
			for _, r := range h.Routes {
				if len(r.Match) > 0 {
					return false
				}
				if refuses(r.Handle) {
					return true
				}
			}
		case !slices.Contains(helpers, h.Handler):
			return false
		}
	}
	return false
}

// refuses tells whether a fixed answer is only a redirection or an error.
func (h handler) refuses() bool {
	if h.Handler != "static_response" {
		return false
	}
	// A number, or a text that can hold a placeholder.
	code, err := strconv.Atoi(strings.Trim(string(h.StatusCode), `"`))
	return h.Abort || err == nil && code >= 300
}

// maxWork limits the hosts that all handlers together repeat.
const maxWork = 1 << 20

// audience is who gets something from each host of a server. "" is any host.
type audience struct {
	gets            map[string][]string // see fact.Route.From
	work            int
	refusesWithPage bool // some are refused by an error, for which there can be a page
}

func (a *audience) give(hosts, from []string) {
	if len(hosts) == 0 {
		hosts = []string{""}
	}
	if a.work += len(hosts); a.work > maxWork {
		return
	}
	for _, h := range hosts {
		if old, ok := a.gets[h]; ok {
			a.gets[h] = collector.EitherSources(old, from)
		} else {
			a.gets[h] = from
		}
	}
}

// apply completes the routes of a server.
func (a *audience) apply(routes []fact.Route) {
	if a.work > maxWork {
		return
	}
	for i, r := range routes {
		hosts := r.Hosts
		if len(hosts) == 0 {
			hosts = []string{""}
		}
		from := []string{}
		for _, h := range hosts {
			if gets, ok := a.gets[h]; ok {
				from = collector.EitherSources(from, gets)
			}
		}
		routes[i].From = from
	}
}
