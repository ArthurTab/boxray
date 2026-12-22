package certificate

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("-----BEGIN CERTIFICATE-----\nMAA=\n-----END CERTIFICATE-----\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { parse(data) })
}
