package iptables

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector/collectortest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add("*filter\n:INPUT DROP [0:0]\n-A INPUT -p tcp --comment \"a b\" --dport 22 -j ACCEPT\nCOMMIT\n")
	f.Fuzz(func(_ *testing.T, s string) { parse(s, nil) })
}
