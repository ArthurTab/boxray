package process

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte(" 1 0 root 0::/init.scope systemd\n"))
	f.Fuzz(func(_ *testing.T, data []byte) {
		_, _ = parse(data, true)
		_, _ = parse(data, false)
	})
}
