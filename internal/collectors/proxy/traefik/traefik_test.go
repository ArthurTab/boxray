package traefik

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/collectortest"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParseRule(f *testing.F) {
	f.Add("(Host(`a`, `b`) || !HostRegexp(`c`)) && PathPrefix(`/d`) && Host(\"a\")")
	f.Fuzz(func(_ *testing.T, rule string) { _, _, _ = parseRule(rule, &proxy.Proxy{}) })
}

func FuzzFiles(f *testing.F) {
	f.Add("http:\n  routers:\n    a: {rule: Host(`a.example.com`), service: b}\n  services:\n    b: {weighted: {services: [{name: b}, {name: b}]}}\n", false)
	f.Add("[http.routers.a]\nrule = \"Host(`a.example.com`)\"\n", true)
	f.Fuzz(func(_ *testing.T, data string, isTOML bool) {
		name := "a.yml"
		if isTOML {
			name = "a.toml"
		}
		var d dynamic
		_ = collector.Decode(name, []byte(data), &d)
		all := files{protocols: map[string]protocol{"http": d.HTTP, "tcp": d.TCP}}
		all.addRoutes(&proxy.Proxy{}, func(string) ([]fact.Endpoint, bool) { return nil, false })
	})
}
