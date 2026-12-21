package caddy

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

// Recorded with Caddy 2.6.2 (Debian 13) on the host and Caddy 2 (official image)
// in a container. The odd and malformed configurations are written by hand.
func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"apps":{"http":{"servers":{"s":{"routes":[{"match":[{"host":["a"]}],"handle":[{"handler":"subroute","routes":[{"handle":[{"handler":"reverse_proxy","upstreams":[{"dial":"b:1"}]}]}]}]}]}}}}}`))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = parse(data) })
}
