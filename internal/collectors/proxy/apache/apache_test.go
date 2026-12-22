package apache

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/collectortest"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/host"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("Define a b\n<VirtualHost *:80>\nServerName x\nProxyPass / balancer://${a}/$1\n</VirtualHost>\n<Proxy balancer://b>\nBalancerMember http://c:1\n</Proxy>\nInclude x"))
	f.Fuzz(func(t *testing.T, data []byte) {
		p := &proxy.Proxy{Instance: collector.Instance{FS: host.UnsupportedFS{}}}
		c := config{Proxy: p, ctx: t.Context(), root: "/", vars: map[string]string{}, balancers: map[string][]string{}}
		c.parse(data, 0)
		c.finish()
	})
}
