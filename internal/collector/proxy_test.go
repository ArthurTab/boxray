package collector

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/fact"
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

func TestProxyMatches(t *testing.T) {
	processes := []fact.Fact{
		fact.Process{PID: 10, PPID: 1, Name: "haproxy"}, fact.Process{PID: 11, PPID: 10, Name: "haproxy"},
		fact.Process{PID: 20, PPID: 1, Name: "haproxy"},
	}
	listen := func(port uint16, pid int) fact.Fact {
		return fact.Listener{Endpoint: fact.Endpoint{Host: "*", Port: port}, Protocol: "tcp", PID: pid}
	}
	first, second := Instance{PID: 10, Ref: fact.ProcessRef(10)}, Instance{PID: 20, Ref: fact.ProcessRef(20)}
	for _, tt := range []struct {
		name  string
		known []fact.Fact
		all   []Instance
		want  bool
	}{
		{"held by the worker", []fact.Fact{listen(80, 11)}, []Instance{first, second}, true},
		{"other ports", []fact.Fact{listen(8443, 11), listen(80, 20)}, []Instance{first}, false},
		{"hidden, alone", []fact.Fact{listen(80, 0)}, []Instance{first}, true},
		{"hidden, one of two", []fact.Fact{listen(80, 0)}, []Instance{first, second}, false},
	} {
		p := Proxy{Instance: first, in: Input{Known: append(tt.known, processes...)}, instances: tt.all}
		for _, address := range []string{"80", "[::]:81", "192.0.2.1", "unix:/x"} {
			p.Listen(address, 80)
		}
		if got := p.matches(); got != tt.want || p.anyPort || len(p.ports) != 2 {
			t.Errorf("%s: got %v, %+v", tt.name, got, p.ports)
		}
	}
}
