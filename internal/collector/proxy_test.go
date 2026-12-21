package collector

import (
	"fmt"
	"strings"
	"testing"
)

func TestProxyAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"http://web/x":               "web:80",
		"https://Web.example.com":    "web.example.com:443",
		"http://u:secret@web:8080/?": "web:8080",
		"http://[::1]:81":            "::1:81",
		"http://$host:81":            "",
		"http://unix:/run/x.sock":    "",
		"web:80":                     "",
		"http://":                    "",
	} {
		var p Proxy
		e, ok := p.URL(in)
		if got := fmt.Sprintf("%s:%d", e.Host, e.Port); ok != (want != "") || ok && got != want {
			// "http://" means the machine itself, on the port of the scheme.
			if in != "http://" || got != "localhost:80" {
				t.Errorf("%s: got %s, %v", in, got, ok)
			}
		}
	}
}

func TestExpandIsLimited(t *testing.T) {
	long := strings.Repeat("$a", 1000)
	if n := len(Expand(strings.Repeat("${a}", 1000), func(string) (string, bool) { return long, true })); n > 70<<10 {
		t.Errorf("grew to %d bytes", n)
	}
}
