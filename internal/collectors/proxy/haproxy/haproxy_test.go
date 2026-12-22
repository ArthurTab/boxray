package haproxy

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("frontend a\nacl x hdr(host) -i b\nuse_backend c if x !{ path /d } || { ssl_fc_sni e }\nbackend c\nserver s 'h':1 # x"))
	f.Fuzz(func(_ *testing.T, data []byte) { parse(data, &proxy.Proxy{}) })
}
