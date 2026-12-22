package cloudflared

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"config":{"ingress":[{"hostname":"a","service":"http://b:1"},{"service":"unix:/x"}]}}`))
	f.Fuzz(func(_ *testing.T, data []byte) {
		if rules, err := parse(data); err == nil {
			add(&proxy.Proxy{}, rules)
		}
	})
}
