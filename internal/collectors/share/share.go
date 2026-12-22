// Package share lists the directories that the machine offers with NFS and Samba.
package share

import (
	"context"
	"errors"
	"io/fs"
	"regexp"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

const (
	nfs       = "nfs-server.service"
	maxShares = 200
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "share", Summary: "Directories offered with NFS and Samba", Phase: collector.Service}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	found := false
	add := func(at fact.Ref, names []string, err error) {
		found = true
		if err != nil {
			d := collector.Diagnostic{Level: collector.LevelWarning, Code: "unresolved_value", Message: "the shares of a file server could not be found"}
			if errors.Is(err, fs.ErrPermission) {
				d.Code, d.Message = "permission_denied", "the shares of a file server are not readable"
			}
			res.Diagnostics = append(res.Diagnostics, d)
		}
		if len(names) > 0 {
			res.Facts = append(res.Facts, fact.Detail{At: at, Name: fact.Shares, Values: names[:min(len(names), maxShares)]})
		}
	}
	for _, f := range in.Known {
		// The kernel serves NFS: there is no process.
		if u, ok := f.(fact.Unit); ok && u.Name == nfs && (u.State == "exited" || u.State == "running") {
			names, err := exports(ctx, in.Host)
			add(fact.Ref{Kind: fact.RefUnit, ID: nfs}, names, err)
		}
	}
	for _, inst := range collector.Instances(in, "smbd") {
		data, err := inst.FS.ReadFile(ctx, "/etc/samba/smb.conf")
		add(inst.Ref, parseSamba(string(data)), err)
	}
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	if !found {
		return res, collector.ErrAbsent
	}
	return res, nil
}

func exports(ctx context.Context, h host.Host) (names []string, err error) {
	data, err := h.ReadFile(ctx, "/etc/exports")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	names = parseExports(string(data))
	files, err := h.Glob(ctx, "/etc/exports.d/*.exports")
	if err != nil {
		return names, nil // the directory is optional
	}
	for _, f := range files[:min(len(files), 100)] {
		data, err := h.ReadFile(ctx, f)
		if err != nil {
			return names, err
		}
		names = append(names, parseExports(string(data))...)
	}
	return names, nil
}

var plain = regexp.MustCompile(`^[\p{L}\p{N} _./@$+-]{1,200}$`)

// parseExports returns the directories, without the clients that may use them.
func parseExports(s string) (dirs []string) {
	s = strings.ReplaceAll(s, "\\\n", " ")
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		dir, _, _ := strings.Cut(strings.ReplaceAll(line, "\t", " "), " ")
		if quoted, ok := strings.CutPrefix(line, `"`); ok {
			dir, _, _ = strings.Cut(quoted, `"`)
		}
		if dir = strings.ReplaceAll(dir, `\040`, " "); strings.HasPrefix(dir, "/") && plain.MatchString(dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// parseSamba returns the names of sections, except those that are not directories.
func parseSamba(s string) (names []string) {
	for line := range strings.Lines(s) {
		name, ok := strings.CutPrefix(strings.TrimSpace(line), "[")
		if !ok {
			continue
		}
		name, _, ok = strings.Cut(name, "]")
		switch strings.ToLower(name) {
		case "global", "printers", "print$":
			continue
		}
		if ok && plain.MatchString(name) {
			names = append(names, name)
		}
	}
	return names
}
