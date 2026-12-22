package nginx

import (
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

func TestAccess(t *testing.T) {
	const anyone, only = "anyone", "allow 10.8.0.0/24; deny all; "
	for _, tt := range []struct{ name, http, server, want string }{
		{"none", "", "", anyone},
		{"server", "", only, "10.8.0.0/24"},
		{"whole configuration", only, "", "10.8.0.0/24"},
		{"replaced inside", only, "location / { allow all; }", anyone},
		{"location", "", "location / { " + only + "proxy_pass http://a:1; }", "10.8.0.0/24"},
		{"one location is open", "", "location / { " + only + "} location /public { }", anyone},
		{"rest is open", "", "location /admin { " + only + "}", anyone},
		{"nested", "", only + "location / { location /x { allow 192.0.2.1; deny all; } }", "192.0.2.1 10.8.0.0/24"},
		{"certificates", "", only + "location ^~ /.well-known/acme-challenge/ { allow all; }", "10.8.0.0/24"},
		{"order", "", "deny 10.8.0.9; allow 10.8.0.0/24; allow 127.0.0.1; deny all;", "10.8.0.0/24 127.0.0.1"},
		{"allows all first", "", "allow all; deny all;", anyone},
		{"no end", "", "allow 10.8.0.0/24;", anyone},
		{"only some refused", "", "deny 192.0.2.1;", anyone},
		{"variable", "", "allow $me; deny all;", anyone},
		{"or a password", "", only + "satisfy any; auth_basic x;", anyone},
		{"and a password", "satisfy any;", only + "satisfy all;", "10.8.0.0/24"},
		{"redirects", "", "return 301 https://$host$request_uri;", ""},
		{"redirects, short", "", "return https://a.example.com;", ""},
		{"answers before the rules", "", only + "return 200 hi;", anyone},
		{"answers some before the rules", "", only + "if ($x) { return 200; }", anyone},
		{"error page", "", only + "error_page 403 /403.html; location = /403.html { internal; allow all; }", "10.8.0.0/24"},
		{"other site when refused", "", "error_page 403 = @other; location / { " + only + "} location @other { proxy_pass http://b:1; }", anyone},
		{"other site when refused, for all", "error_page 403 @other;", "location / { " + only + "} location @other { }", anyone},
		{"named location", "", "location / { " + only + "try_files $uri @app; } location @app { proxy_pass http://b:1; }", "10.8.0.0/24"},
		{"certain files, then nothing", "", "location / { " + only + "} location /pub { rewrite ^/pub/(.*)$ /$1 break; return 403; proxy_pass http://b:1; }", anyone},
		{"nothing, but for some", "", "if ($arg_k = x) { break; } return 403;", anyone},
		{"rewritten, then nothing", "", "rewrite ^/dl/(.*)$ /files/$1 last; return 403; location /files { proxy_pass http://b:1; }", anyone},
		{"code before the rules", "", only + "location / { rewrite_by_lua_block { ngx.say('{}') } proxy_pass http://a:1; }", anyone},
		{"code after the rules", "", only + "location / { content_by_lua_block { ngx.say('hi') } }", "10.8.0.0/24"},
		{"forged address", "set_real_ip_from 0.0.0.0/0;", only, anyone},
		{"address from a proxy", "set_real_ip_from 192.0.2.7;", only, "10.8.0.0/24"},
		{"rewritten to an internal location", "", "location / { " + only + "} location /pub { rewrite ^ /int last; return 404; } location /int { internal; proxy_pass http://b:1; }", anyone},
		{"program when refused", "", "error_page 403 =200 /public; location / { " + only + "} location = /public { internal; proxy_pass http://b:1; }", anyone},
		{"socket", "", "allow unix:; allow 10.8.0.0/24; deny all;", anyone},
		{"nobody", "", "deny all;", ""},
		{"other methods", "", "location / { " + only + "limit_except GET { allow all; } }", anyone},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ds, ok := parse([]byte("http { "+tt.http+" server { server_name a.example.com; "+tt.server+" } }"), nil)
			c := config{Proxy: &proxy.Proxy{}}
			c.walk(ds)
			if !ok || len(c.Routes()) == 0 {
				t.Fatal("not understood")
			}
			for _, r := range c.Routes() {
				got := strings.Join(r.From, " ")
				if r.From == nil {
					got = anyone
				}
				if got != tt.want {
					t.Errorf("got %q, want %q", got, tt.want)
				}
			}
		})
	}
}
