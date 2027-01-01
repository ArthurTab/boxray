// Package ddns finds what keeps a domain on the changing address of the machine. The
// jobs of cron are found by its own collector.
package ddns

import (
	"context"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "ddns", Summary: "Timers, services and containers that update a dynamic DNS", Phase: collector.Service}
}

// Collect goes by names only. The configuration of these tools has the tokens that
// give control over the domain.
func (Collector) Collect(_ context.Context, in collector.Input) (collector.Result, error) {
	res := collector.Result{Facts: collector.Named(in, fact.DDNS, collector.DDNSName, collector.DDNSName)}
	// Started by rc.local or a process manager, or in an image with another name.
	for _, program := range []string{"cloudflare-ddns", "ddclient", "ddns-go", "ddns-updater", "godns", "inadyn", "noip-duc", "noip2"} {
		for _, inst := range collector.Instances(in, program) {
			res.Facts = append(res.Facts, fact.Detail{At: inst.Ref, Name: fact.DDNS, Values: []string{collector.DDNSName(program)}})
		}
	}
	if len(res.Facts) == 0 {
		return res, collector.ErrAbsent
	}
	return res, nil
}
