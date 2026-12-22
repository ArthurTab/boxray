package firewalld

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add("public (default, active)\n  target: default\n  ports: 80/tcp\n\trule x\n")
	f.Fuzz(func(_ *testing.T, s string) { parse(s) })
}
