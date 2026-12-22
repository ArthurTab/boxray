// Package coolify names the containers that Coolify manages.
package coolify

import (
	"context"
	"fmt"
	"regexp"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "coolify", Summary: "Projects, environments and resources of Coolify", Phase: collector.Service}
}

// Collect only reads the labels that Coolify puts on containers. Its database and
// its .env hold the credentials of everything it deploys.
func (Collector) Collect(_ context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	odd := 0
	for _, f := range in.Known {
		c, ok := f.(fact.Container)
		if !ok || c.Labels["coolify.managed"] != "true" {
			continue
		}
		name := func(label string) string {
			value := c.Labels["coolify."+label]
			if value != "" && !slug.MatchString(value) {
				odd++
				return ""
			}
			return value
		}
		res.Facts = append(res.Facts, fact.Deployment{
			At: fact.Ref{Kind: fact.RefContainer, ID: c.ID}, By: "coolify",
			Project: name("projectName"), Environment: name("environmentName"), Resource: name("resourceName"), Type: name("type"),
		})
	}
	if len(res.Facts) == 0 {
		return res, collector.ErrAbsent
	}
	if odd > 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error",
			Message: fmt.Sprintf("%d labels of Coolify do not look like names and were ignored", odd),
		})
	}
	return res, nil
}

// slug is how Coolify writes names in labels. Anyone can set labels, so a value
// that is something else is not repeated.
var slug = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}_-]{0,99}$`)
