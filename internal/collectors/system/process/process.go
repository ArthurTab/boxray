// Package process lists the running processes and who owns them.
package process

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// The arguments of a process often hold secrets: never request args or cmd.
var (
	// comm is last because it is the only column that may contain spaces. The
	// widths keep ps from truncating the columns before it.
	full = []string{"ps", "-e", "-o", "pid=,ppid=,user:64=,cgroup:512=,comm="}
	// The ps of BusyBox knows neither widths nor cgroups, and always lists all
	// processes.
	busybox = []string{"ps", "-o", "pid=,ppid=,user=,comm="}
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "process", Summary: "Running processes, with their unit or container", Phase: collector.Base}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	warn := func(code, message string) {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: code, Message: message,
		})
	}

	hasCgroup := true
	out, err := in.Host.Run(ctx, host.Command{Args: full, Privileged: true})
	if err == nil && out.ExitCode != 0 && strings.Contains(string(out.Stderr), "bad -o argument") {
		hasCgroup = false
		warn("unsupported_output", "ps cannot show cgroups: the units and containers of processes are unknown")
		out, err = in.Host.Run(ctx, host.Command{Args: busybox, Privileged: true})
	}
	if errors.Is(err, fs.ErrNotExist) {
		warn("command_missing", "ps is not installed")
	}
	if err != nil {
		return res, err
	}
	if out.ExitCode != 0 {
		return res, fmt.Errorf("ps: exit code %d", out.ExitCode)
	}

	facts, bad := parse(out.Stdout, hasCgroup)
	res.Facts = facts
	if bad > 0 {
		warn("parse_error", fmt.Sprintf("ps: %d lines were not understood", bad))
	}
	// /proc can be mounted so that users only see their own processes.
	if !slices.ContainsFunc(facts, func(f fact.Fact) bool { p, ok := f.(fact.Process); return ok && p.PID == 1 }) {
		warn("permission_denied", "the processes of other users are hidden")
	}
	return res, nil
}

func parse(data []byte, hasCgroup bool) (facts []fact.Fact, bad int) {
	for line := range strings.Lines(string(data)) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		p := fact.Process{}
		name := 3
		if hasCgroup {
			name = 4
		}
		if len(fields) <= name {
			bad++
			continue
		}
		var err1, err2 error
		p.PID, err1 = strconv.Atoi(fields[0])
		p.PPID, err2 = strconv.Atoi(fields[1])
		// A user name with a space, as Active Directory allows, shifts the columns.
		shifted := hasCgroup && fields[3] != "-" && !strings.Contains(fields[3], ":")
		if err1 != nil || err2 != nil || shifted {
			bad++
			continue
		}
		p.User = fields[2]
		p.Name = strings.TrimSuffix(strings.Join(fields[name:], " "), " <defunct>")
		if hasCgroup {
			if p.Guest = collector.CgroupGuest(fields[3]); p.Guest == "" {
				p.Unit, p.ContainerID = collector.CgroupOwner(fields[3])
				p.Session = collector.CgroupSession(fields[3])
			}
		}
		facts = append(facts, p)
	}
	return facts, bad
}
