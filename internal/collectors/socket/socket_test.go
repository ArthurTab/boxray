package socket

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("@ 0::/x,\ntcp LISTEN 0 1 [::1]:80 *:* users:((\"a\",pid=1,fd=3))\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _, _ = parse(data) })
}
