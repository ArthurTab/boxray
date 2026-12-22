package ngrok

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"tunnels":[{"public_url":"https://a","config":{"addr":"80"}}]}`))
	f.Fuzz(func(_ *testing.T, data []byte) {
		if tunnels, err := parse(data); err == nil {
			add(&proxy.Proxy{}, tunnels)
		}
	})
}
