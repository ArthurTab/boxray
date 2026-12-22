package nginx

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("http { upstream a { server b:1; } server { server_name x '~y'; set $u a; location ~ /p { proxy_pass http://$u; } } }"))
	f.Add([]byte("a_by_lua_block { x = {} } b \"c\\\"\" ${d};"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		ds, _ := parse(data, func(string) []directive { return nil })
		c := config{Proxy: &proxy.Proxy{}}
		c.walk(ds)
	})
}
