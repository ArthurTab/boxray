package ufw

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("*filter\n-A ufw-before-input -p tcp --dport 22 -j ACCEPT\n### tuple ### allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in_eth0\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { parseFile(data); parseUser(data) })
}
