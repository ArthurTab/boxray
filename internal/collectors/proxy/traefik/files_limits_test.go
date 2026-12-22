package traefik

import (
	"testing"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/proxy"
	"github.com/ArthurTab/boxray/internal/fact"
)

// Without a limit, this takes days.
func TestServicesThatListThemselves(t *testing.T) {
	var d dynamic
	data := "http: {services: {a: {weighted: {services: ["
	for range 1000 {
		data += "{name: a},"
	}
	if err := collector.Decode("x.yml", []byte(data+"]}}}}"), &d); err != nil {
		t.Fatal(err)
	}
	f := files{protocols: map[string]protocol{"http": d.HTTP}}
	none := func(string) ([]fact.Endpoint, bool) { return nil, false }
	if found, _ := f.find(&proxy.Proxy{}, "http", "a", none, 0); len(found) != 0 || f.visits > 2*maxVisits {
		t.Errorf("found %d in %d visits", len(found), f.visits)
	}
}
