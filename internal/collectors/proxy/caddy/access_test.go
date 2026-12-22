package caddy

import (
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

func TestAccess(t *testing.T) {
	const (
		anyone  = "anyone"
		only    = `"remote_ip":{"ranges":["10.8.0.0/24"]}`
		others  = `{"match":[{"not":[{` + only + `}]}],"handle":[{"handler":"static_response","status_code":403}]},`
		handler = `{"handler":"reverse_proxy","upstreams":[{"dial":"a:1"}]}`
		site    = `{"handle":[` + handler + `]}`
		refused = `{"handle":[{"handler":"static_response","abort":true}]}`
	)
	for _, tt := range []struct{ name, routes, want string }{
		{"none", site, anyone},
		{"guard", others + site, "10.8.0.0/24"},
		{"guard after", site + "," + strings.TrimSuffix(others, ","), anyone},
		{"guard that aborts", strings.ReplaceAll(others, `"status_code":403`, `"abort":true`) + site, "10.8.0.0/24"},
		{"guard with a text as code", strings.ReplaceAll(others, `403`, `"403"`) + site, "10.8.0.0/24"},
		{"guard with an error", strings.ReplaceAll(others, `static_response`, `error`) + site, "10.8.0.0/24"},
		{"guard in a block", `{"group":"g","match":[{"not":[{` + only + `}]}],"handle":[{"handler":"subroute","routes":[` + refused + `]}]},` + site, "10.8.0.0/24"},
		{"guard that another route can replace", `{"group":"g","match":[{"path":["/x"]}],"handle":[{"handler":"headers"}]},{"group":"g",` + others[1:] + site, anyone},
		{"guard that answers", strings.ReplaceAll(others, `403`, `200`) + site, anyone},
		{"guard with a placeholder", strings.ReplaceAll(others, `403`, `"{x}"`) + site, anyone},
		{"guard of one path", strings.ReplaceAll(others, `"not"`, `"path":["/admin"],"not"`) + site, anyone},
		{"guard of another kind", strings.ReplaceAll(others, `[{`+only, `[{"method":["GET"],`+only) + site, anyone},
		{"guard believes headers", strings.ReplaceAll(others, `"ranges"`, `"forwarded":true,"ranges"`) + site, anyone},
		{"allowed, then refused", `{"match":[{` + only + `}],"handle":[` + handler + `]},` + refused, "10.8.0.0/24"},
		{"allowed, or else files", `{"match":[{` + only + `}],"handle":[` + handler + `]},{"handle":[{"handler":"file_server"}]}`, anyone},
		{"allowed, or a header", `{"match":[{` + only + `},{"header":{"X":["y"]}}],"handle":[` + handler + `]}`, anyone},
		{"unknown handler", `{"match":[{` + only + `}],"handle":[` + handler + `]},{"handle":[{"handler":"new_thing"}]}`, anyone},
		{"placeholder", strings.ReplaceAll(others, `10.8.0.0/24`, `{env.VPN}`) + site, anyone},
		{"redirection", `{"handle":[{"handler":"static_response","status_code":308}]}`, ""},
		{"files", others + `{"handle":[{"handler":"encode"},{"handler":"file_server"}]}`, "10.8.0.0/24"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := gets(t, `[{"match":[{"host":["a.example.com"]}],"handle":[{"handler":"subroute","routes":[`+tt.routes+`]}]}]`, "")["a.example.com"]; got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}

	server := func(before, routes string) string {
		p := &proxy.Proxy{}
		if err := parse([]byte(`{"apps":{"http":{"servers":{"s":{`+before+`"routes":[`+routes+`]}}}}}`), p); err != nil {
			t.Fatal(err)
		}
		if r := p.Routes()[0]; r.From != nil {
			return strings.Join(r.From, " ")
		}
		return anyone
	}
	host := `{"terminal":true,"match":[{"host":["a.example.com"],` + only + `}],"handle":[` + handler + `]}`
	fromHeader := strings.ReplaceAll(host, "remote_ip", "client_ip")
	for _, tt := range []struct{ name, before, routes, want string }{
		{"falls to nothing else", "", host + "," + site, "10.8.0.0/24"},
		{"falls to all", "", strings.ReplaceAll(host, "true", "false") + "," + site, anyone},
		{"address from a header", "", fromHeader, "10.8.0.0/24"},
		{"from proxies", `"trusted_proxies":{"source":"static","ranges":["192.0.2.0/24"]},`, fromHeader, "10.8.0.0/24"},
		{"from anyone", `"trusted_proxies":{"source":"static","ranges":["0.0.0.0/0"]},`, fromHeader, anyone},
		{"from a list elsewhere", `"trusted_proxies":{"source":"cloud"},`, fromHeader, anyone},
	} {
		if got := server(tt.before, tt.routes); got != tt.want {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}

	wildcard := `[{"match":[{"host":["*.example.com"]}],"handle":[{"handler":"subroute","routes":[
		{"match":[{"host":["a.example.com"]}],"handle":[{"handler":"subroute","routes":[` + others + site + `]}]},
		{"match":[{"host":["b.example.com"]}],"handle":[` + handler + `]},` + refused + `]}]}]`
	got := gets(t, wildcard, "")
	if got["a.example.com"] != "10.8.0.0/24" || got["b.example.com"] != anyone || got["*.example.com"] != "" {
		t.Errorf("wildcard: %q", got)
	}

	pages := `[{"handle":[{"handler":"file_server"}]}]`
	guarded := `[{"match":[{"host":["a.example.com"]}],"handle":[{"handler":"subroute","routes":[` + others + site + `]}]}]`
	if got := gets(t, guarded, pages)["a.example.com"]; got != "10.8.0.0/24" {
		t.Errorf("error pages: %q", got)
	}
	ownPages := strings.ReplaceAll(pages, `{"handle"`, `{"match":[{"host":["a.example.com"]}],"handle"`)
	if got := gets(t, strings.ReplaceAll(guarded, "static_response", "error"), ownPages)["a.example.com"]; got != anyone {
		t.Errorf("error pages for those who are refused: %q", got)
	}
}

func gets(t *testing.T, routes, errorRoutes string) map[string]string {
	t.Helper()
	if errorRoutes == "" {
		errorRoutes = "[]"
	}
	p := &proxy.Proxy{}
	if err := parse([]byte(`{"apps":{"http":{"servers":{"s":{"routes":`+routes+`,"errors":{"routes":`+errorRoutes+`}}}}}}`), p); err != nil {
		t.Fatal(err)
	}
	found := map[string]string{}
	for _, r := range p.Routes() {
		for _, h := range r.Hosts {
			if found[h] = strings.Join(r.From, " "); r.From == nil {
				found[h] = "anyone"
			}
		}
	}
	return found
}
