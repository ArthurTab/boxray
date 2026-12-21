package caddy

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

// Recorded with Caddy 2.6.2 (Debian 13) on the host and Caddy 2 (official image)
// in a container. The odd and malformed configurations are written by hand.
func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"apps":{"http":{"servers":{"s":{"routes":[{"match":[{"host":["a"]}],"handle":[{"handler":"subroute","routes":[{"handle":[{"handler":"reverse_proxy","upstreams":[{"dial":"b:1"}]}]}]}]}]}}}}}`))
	f.Fuzz(func(_ *testing.T, data []byte) { _ = parse(data, &collector.Proxy{}) })
}

func TestParseLimit(t *testing.T) {
	hosts := `"h"`
	for i := range 2000 {
		hosts += fmt.Sprintf(`,"h%d"`, i)
	}
	inner := strings.Repeat(`{"handle":[{"handler":"reverse_proxy"}]},`, 2000)
	var p collector.Proxy
	if err := parse([]byte(`{"apps":{"http":{"servers":{"s":{"routes":[{"match":[{"host":[`+hosts+
		`]}],"handle":[{"handler":"subroute","routes":[`+strings.TrimSuffix(inner, ",")+`]}]}]}}}}}`), &p); err != nil {
		t.Fatal(err)
	}
	if n := len(p.Routes()); !p.Full() || n == 0 || n > 10 {
		t.Errorf("%d routes", n)
	}
}
