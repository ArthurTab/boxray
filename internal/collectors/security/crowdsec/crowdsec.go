// Package crowdsec lists what CrowdSec knows how to watch.
package crowdsec

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "crowdsec", Summary: "Collections of CrowdSec", Phase: collector.Service}
}

var name = regexp.MustCompile(`^[\w.-]{1,100}$`)

// Collect only lists names of files: those that they contain, and the database,
// have addresses of people and keys of the API.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	instances := collector.Instances(in, "crowdsec")
	if len(instances) == 0 {
		return res, collector.ErrAbsent
	}
	for _, inst := range instances {
		files, err := inst.FS.Glob(ctx, "/etc/crowdsec/collections/*")
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if err != nil {
			d := collector.Diagnostic{Level: collector.LevelWarning, Code: "unresolved_value", Message: "the collections of CrowdSec could not be found"}
			if errors.Is(err, fs.ErrPermission) {
				d.Code, d.Message = "permission_denied", "the collections of CrowdSec are not readable"
			}
			res.Diagnostics = append(res.Diagnostics, d)
			continue
		}
		var found []string
		for _, f := range files {
			base := path.Base(f)
			if n := strings.TrimSuffix(base, path.Ext(base)); strings.HasPrefix(path.Ext(base), ".y") && name.MatchString(n) {
				found = append(found, n)
			}
		}
		if len(found) > 0 {
			res.Facts = append(res.Facts, fact.Detail{At: inst.Ref, Name: fact.Collections, Values: found})
		}
	}
	return res, nil
}
