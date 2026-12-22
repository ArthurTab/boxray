package nftables

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add(`{"nftables":[{"chain":{"family":"ip","table":"t","name":"c","hook":"input"}},{"rule":{"family":"ip","table":"t","chain":"c","expr":[{"match":{"op":"==","left":{"payload":{"protocol":"tcp","field":"dport"}},"right":{"set":[22,{"range":[1,2]}]}}},{"accept":null}]}}]}`)
	f.Fuzz(func(_ *testing.T, s string) {
		if rs, err := parse([]byte(s)); err == nil {
			rs.firewall("ipv4", true, nil)
			rs.filtersForwarded()
		}
	})
}
