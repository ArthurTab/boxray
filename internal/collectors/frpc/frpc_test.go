package frpc

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParseINI(f *testing.F) {
	f.Add("[common]\nincludes = a\n[b]\nlocal_port = 1\nrole = visitor\n")
	f.Fuzz(func(_ *testing.T, s string) { parseINI(s) })
}
