package openvpn

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("dev tun\nserver 10.8.0.0 255.255.255.0 # x\nserver-ipv6 fd42::/112\n<key>\ndev tun9\n</key>\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { parse(data) })
}
