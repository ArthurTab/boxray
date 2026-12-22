package phpfpm

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("[www]\nlisten = /run/php/$pool.sock ; x\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { parse(data) })
}
