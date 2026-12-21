package traefik

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParseRule(f *testing.F) {
	f.Add("(Host(`a`, `b`) || !HostRegexp(`c`)) && PathPrefix(`/d`) && Host(\"a\")")
	f.Fuzz(func(_ *testing.T, rule string) { _, _, _ = parseRule(rule, &collector.Proxy{}) })
}
