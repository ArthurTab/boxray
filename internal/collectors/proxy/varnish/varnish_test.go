package varnish

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add("backend a { .host = \"b\"; .probe = { .url = \"/\"; } } include \"x\"; {\"y\"}")
	f.Fuzz(func(_ *testing.T, s string) { parse(s) })
}
