package fail2ban

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add("`- Jail list:\ta, b\n")
	f.Fuzz(func(_ *testing.T, s string) { parse(s) })
}
