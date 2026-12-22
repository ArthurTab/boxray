package tailscale

import (
	"encoding/json"
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzAdd(f *testing.F) {
	f.Add([]byte(`{"TCP":{"1":{"TCPForward":"a:1"}},"Web":{"a:1":{"Handlers":{"/":{"Proxy":"3000"}}}},"AllowFunnel":{"a:1":true}}`))
	f.Fuzz(func(_ *testing.T, data []byte) {
		var c config
		if json.Unmarshal(data, &c) == nil {
			add(&proxy.Proxy{}, c)
		}
	})
}
