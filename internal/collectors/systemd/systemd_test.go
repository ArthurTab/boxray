package systemd

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("Id=a.service\nMainPID=1\n\nId=b\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = parse(data) })
}
