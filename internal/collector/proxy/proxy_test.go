package proxy

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

func TestProxyAddresses(t *testing.T) {
	for in, want := range map[string]string{
		"http://web/x":               "web:80",
		"https://Web.example.com":    "web.example.com:443",
		"http://u:secret@web:8080/?": "web:8080",
		"http://[::1]:81":            "::1:81",
		"http://$host:81":            "",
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

func TestSocketPath(t *testing.T) {
	for in, want := range map[string]string{
		"/run/a.sock": "/run/a.sock", "unix:/run/a.sock": "/run/a.sock", "unix//run/a.sock": "/run/a.sock",
		"unix:/var/run/php/../a.sock:/x": "/run/a.sock", "unix:///run/a.sock": "/run/a.sock",
		"unix:run/a.sock": "", "/run/$name.sock": "", "unix:@abstract/x": "", "/a b/BOXRAY": "",
	} {
		if got := SocketPath(in); got != want {
			t.Errorf("%s: got %q, want %q", in, got, want)
		}
	}
	var p Proxy
	if e, ok := p.URL("http://unix:/run/x.sock:/uri"); !ok || e != (fact.Endpoint{Socket: "/run/x.sock"}) {
		t.Errorf("got %+v, %v", e, ok)
	}
}

func TestExpandIsLimited(t *testing.T) {
	long := strings.Repeat("$a", 1000)
	if n := len(new(Proxy).Expand(strings.Repeat("${a}", 1000), func(string) (string, bool) { return long, true })); n > 70<<10 {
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
	first, second := collector.Instance{PID: 10, Ref: fact.ProcessRef(10)}, collector.Instance{PID: 20, Ref: fact.ProcessRef(20)}
	for _, tt := range []struct {
		name  string
		known []fact.Fact
		all   []collector.Instance
		want  bool
	}{
		{"held by the worker", []fact.Fact{listen(80, 11)}, []collector.Instance{first, second}, true},
		{"other ports", []fact.Fact{listen(8443, 11), listen(80, 20)}, []collector.Instance{first}, false},
		{"hidden, alone", []fact.Fact{listen(80, 0)}, []collector.Instance{first}, true},
		{"hidden, one of two", []fact.Fact{listen(80, 0)}, []collector.Instance{first, second}, false},
	} {
		p := Proxy{Instance: first, in: collector.Input{Known: append(tt.known, processes...)}, instances: tt.all}
		for _, address := range []string{"80", "[::]:81", "192.0.2.1", "unix:/x"} {
			p.Listen(address, 80)
		}
		if got := p.matches(); (got == yes) != tt.want || p.anyPort || len(p.ports) != 2 {
			t.Errorf("%s: got %v, %+v", tt.name, got, p.ports)
		}
	}
}

func TestLimits(t *testing.T) {
	var p Proxy
	hosts, upstreams := make([]string, 300), make([]fact.Endpoint, 300)
	if p.Add(fact.Route{Hosts: hosts, Upstreams: upstreams}); !p.Full() {
		t.Error("the graph would hold 90000 hosts")
	}
	p = Proxy{}
	for range 100 {
		p.Expand("$a", func(string) (string, bool) { return strings.Repeat("a", 60<<10), true })
	}
	if !p.Full() || p.expanded > maxBytes+64<<10 {
		t.Errorf("expanded %d bytes", p.expanded)
	}
}

func TestURLReference(t *testing.T) {
	for s, want := range map[string]string{
		"http://127.0.0.1:3000$1":   "127.0.0.1:3000",
		"http://127.0.0.1:3000$1/a": "127.0.0.1:3000",
		"http://bob:1234$x@host/":   "host:80",
		"http://bob:1234$/x@host/":  "",
		"http://a$1":                "",
	} {
		got := ""
		if e, ok := new(Proxy).URL(s); ok {
			got = fmt.Sprintf("%s:%d", e.Host, e.Port)
		}
		if got != want {
			t.Errorf("%s: got %q, want %q", s, got, want)
		}
	}
}
