package manager

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add("[include]\nfiles = a b\n[program:x]\ncommand = /bin/y z\n")
	f.Fuzz(func(_ *testing.T, s string) { parse(s) })
}
