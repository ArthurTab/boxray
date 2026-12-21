package socket

import (
	"testing"
	"time"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/collectortest"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host/hosttest"
)

func TestCollect(t *testing.T) { collectortest.Run(t, New()) }

func FuzzParse(f *testing.F) {
	f.Add([]byte("@ 0::/x,\ntcp LISTEN 0 1 [::1]:80 *:* users:((\"a\",pid=1,fd=3))\n"))
	f.Fuzz(func(_ *testing.T, data []byte) { _, _, _ = parse(data) })
}

func TestSample(t *testing.T) {
	at := func(port uint16) fact.Endpoint { return fact.Endpoint{Host: "127.0.0.1", Port: port} }
	connection := func(from, to uint16) fact.Connection {
		return fact.Connection{Local: at(from), Remote: at(to), Protocol: "tcp", PID: 1}
	}
	listener := func(port uint16) fact.Listener { return fact.Listener{Endpoint: at(port), Protocol: "tcp", PID: 2} }

	s := newSample([]fact.Fact{listener(80), connection(50000, 80), connection(80, 50000)})
	s.add([]fact.Fact{connection(50001, 80), connection(80, 50001), connection(50002, 90), connection(90, 50002)})
	s.add([]fact.Fact{listener(90), connection(50003, 90)})
	got := s.connections()
	if len(got) != 1 || got[0] != fact.Fact(connection(50002, 90)) {
		t.Errorf("got %+v", got)
	}
}

func TestSampleEnds(t *testing.T) {
	h := hosttest.New(t, "testdata/unprivileged")
	res, err := New().Collect(t.Context(), collector.Input{Host: h, Sample: time.Millisecond})
	if err != nil || len(res.Facts) == 0 {
		t.Errorf("got %d facts, %v", len(res.Facts), err)
	}
}
