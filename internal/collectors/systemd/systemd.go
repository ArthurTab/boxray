// Package systemd lists the services, sockets and timers of the system manager.
package systemd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// Only the listed properties are requested: Environment and ExecStart hold
// secrets. So does Description, which systemd-run sets to the command line.
var show = []string{
	"systemctl", "show", "--no-pager", "-p", "Id,LoadState,SubState,MainPID,Triggers",
	"--", "*.service", "*.socket", "*.timer",
}

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "systemd", Summary: "Services, sockets and timers of systemd", Phase: collector.Base}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	out, err := in.Host.Run(ctx, host.Command{Args: show})
	if errors.Is(err, fs.ErrNotExist) {
		return res, collector.ErrAbsent
	}
	if err != nil {
		return res, err
	}
	if out.ExitCode != 0 {
		// Installed but not running, as in a container or with another init.
		if strings.Contains(string(out.Stderr), "has not been booted with systemd") {
			return res, collector.ErrAbsent
		}
		if strings.Contains(string(out.Stderr), "Permission denied") {
			return res, fmt.Errorf("systemctl: %w", fs.ErrPermission)
		}
		return res, fmt.Errorf("systemctl: exit code %d", out.ExitCode)
	}
	facts, bad := parse(out.Stdout)
	res.Facts = facts
	if bad > 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error",
			Message: fmt.Sprintf("systemctl: %d units were not understood", bad),
		})
	}
	return res, nil
}

// parse reads one block of "Property=value" lines per unit. Their order varies.
func parse(data []byte) (facts []fact.Fact, bad int) {
	for block := range strings.SplitSeq(string(data), "\n\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		p := map[string]string{}
		for line := range strings.SplitSeq(block, "\n") {
			if key, value, ok := strings.Cut(line, "="); ok {
				p[key] = value
			}
		}
		pid := 0
		var err error
		if s := p["MainPID"]; s != "" { // only services have one
			pid, err = strconv.Atoi(s)
		}
		if p["Id"] == "" || err != nil {
			bad++
			continue
		}
		if p["LoadState"] == "not-found" {
			continue // mentioned by another unit, but not installed
		}
		facts = append(facts, fact.Unit{
			Name:     p["Id"],
			State:    p["SubState"],
			MainPID:  pid,
			Triggers: strings.Fields(p["Triggers"]),
		})
	}
	return facts, bad
}
