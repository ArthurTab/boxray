package share

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add("/srv/a *(rw)\n\"/srv/b c\" x\n[media]\n")
	f.Fuzz(func(_ *testing.T, s string) { parseExports(s); parseSamba(s) })
}
