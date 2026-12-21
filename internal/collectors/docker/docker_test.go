package docker

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("{\"id\":\"a\",\"ports\":{\"80/tcp\":[{\"HostPort\":\"1\"}]}}\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _ = parse(data) })
}
