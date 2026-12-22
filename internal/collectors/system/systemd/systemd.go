// Package systemd lists the services, sockets and timers of the system manager.
package systemd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/env"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// Only the listed properties are requested: ExecStart holds secrets, and so does
// Description, which systemd-run sets to the command line. So does Environment,
// of which only addresses are kept.
var show = []string{
	"systemctl", "show", "--no-pager", "-p", "Id,LoadState,SubState,MainPID,Triggers,FragmentPath,Environment,EnvironmentFiles",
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
	units, bad := parse(out.Stdout)
	files, denied, left := map[string][]string{}, 0, maxBytes
	for _, u := range units {
		res.Facts = append(res.Facts, u.Unit)
		if u.MainPID == 0 {
			continue
		}
		for _, pattern := range u.files {
			vars, done := files[pattern]
			if !done && len(files) < maxFiles && ctx.Err() == nil {
				vars, err = readFiles(ctx, in.Host, pattern, &left)
				if errors.Is(err, fs.ErrPermission) {
					denied++
				}
				files[pattern] = vars
			}
			u.env = append(u.env, vars...)
		}
		res.Facts = append(res.Facts, env.Dependencies(fact.Ref{Kind: fact.RefUnit, ID: u.Name}, "", u.env)...)
	}
	if left <= 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error", Message: "the environment files of services are too large, some were not read",
		})
	}
	if denied > 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelInfo, Code: "permission_denied",
			Message: fmt.Sprintf("%d environment files of services are not readable", denied),
		})
	}
	if bad > 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error",
			Message: fmt.Sprintf("systemctl: %d units were not understood", bad),
		})
	}
	return res, nil
}

const (
	// maxFiles limits the environment files that are read, one by one.
	maxFiles = 100
	// maxBytes limits all of them together: users can own some.
	maxBytes = 4 << 20
)

func readFiles(ctx context.Context, h host.Host, pattern string, left *int) (vars []string, err error) {
	names := []string{pattern}
	if strings.ContainsAny(pattern, "*?[") {
		if names, err = h.Glob(ctx, pattern); err != nil {
			return nil, err
		}
	}
	for _, name := range names[:min(len(names), maxFiles)] {
		if *left <= 0 {
			break
		}
		data, err := h.ReadFile(ctx, name)
		if err != nil {
			return vars, err
		}
		if *left -= len(data); *left <= 0 {
			break
		}
		for line := range strings.Lines(string(data)) {
			if name, value, ok := strings.Cut(strings.TrimSpace(line), "="); ok && name != "" && name[0] != '#' && name[0] != ';' && env.HoldsAddress(strings.TrimSpace(name)+"="+value) {
				vars = append(vars, strings.TrimSpace(name)+"="+strings.Trim(strings.TrimSpace(value), `"'`))
			}
		}
	}
	return vars, nil
}

type unit struct {
	fact.Unit
	env   []string
	files []string
}

// parse reads one block of "Property=value" lines per unit. Their order varies.
func parse(data []byte) (units []unit, bad int) {
	for block := range strings.SplitSeq(string(data), "\n\n") {
		if strings.TrimSpace(block) == "" {
			continue
		}
		p := map[string]string{}
		var files []string
		for line := range strings.SplitSeq(block, "\n") {
			key, value, ok := strings.Cut(line, "=")
			switch {
			case key == "EnvironmentFiles": // one line for each
				name, _, _ := strings.Cut(value, " (ignore_errors=")
				if path.IsAbs(name) {
					files = append(files, name)
				}
			case ok:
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
		if p["LoadState"] == "masked" {
			p["FragmentPath"] = "" // where the link that disables it is
		}
		units = append(units, unit{fact.Unit{
			Name:     p["Id"],
			State:    p["SubState"],
			MainPID:  pid,
			Triggers: strings.Fields(p["Triggers"]),
			Path:     p["FragmentPath"],
		}, split(p["Environment"]), files})
	}
	return units, bad
}

// split cuts the value of Environment, such as `A=b "C=d e"`, into variables.
func split(s string) (words []string) {
	var b strings.Builder
	quote := byte(0)
	flush := func() {
		if b.Len() > 0 {
			words = append(words, b.String())
		}
		b.Reset()
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case c == '\\' && i+1 < len(s):
			i++
			b.WriteByte(s[i])
		case c == quote:
			quote = 0
		case quote != 0:
			b.WriteByte(c)
		case c == '"' || c == '\'':
			quote = c
		case c == ' ':
			flush()
		default:
			b.WriteByte(c)
		}
	}
	flush()
	return words
}
