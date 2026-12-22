// Package guest lists the virtual machines and system containers of the machine.
package guest

import (
	"context"
	"errors"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "guest", Summary: "Virtual machines and system containers of libvirt, Proxmox, LXC and Incus", Phase: collector.Service}
}

// places are where each tool has one file or directory for each guest.
var places = []struct {
	tool, kind, pattern string
}{
	{"proxmox", vm, "/etc/pve/qemu-server/*.conf"},
	{"proxmox", container, "/etc/pve/lxc/*.conf"},
	{"libvirt", vm, "/etc/libvirt/qemu/*.xml"},
	{"incus", container, "/var/lib/incus/containers/*"},
	{"incus", vm, "/var/lib/incus/virtual-machines/*"},
	{"lxd", container, "/var/snap/lxd/common/lxd/containers/*"},
	{"lxd", vm, "/var/snap/lxd/common/lxd/virtual-machines/*"},
	{"lxc", container, "/var/lib/lxc/*"},
}

const (
	vm        = "vm"
	container = "container"
	// maxGuests limits those of one tool. Proxmox takes a round trip for each.
	maxGuests = 200
)

var plain = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N} _.+-]{0,99}$`)

// Collect goes by names of files: virsh can start a daemon that is stopped, and the
// definition of a machine can have the password of its screen.
func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	running, visible := map[string]bool{}, false
	for _, f := range in.Known {
		if p, ok := f.(fact.Process); ok {
			visible = visible || p.PID == 1 && p.Unit != "" // cgroups are known
			if p.Guest != "" {
				running[p.Guest] = true
			}
		}
	}
	proxmox, denied, tooMany := false, false, false
	for _, place := range places {
		if place.tool == "lxc" && proxmox {
			continue // the same ones
		}
		names, err := in.Host.Glob(ctx, place.pattern)
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		if errors.Is(err, fs.ErrPermission) {
			denied = true
		}
		if len(names) > maxGuests {
			names, tooMany = names[:maxGuests], true
		}
		for _, file := range names {
			id := path.Base(file)
			if ext := path.Ext(place.pattern); ext != "" {
				id = strings.TrimSuffix(id, ext)
			}
			if !plain.MatchString(id) {
				continue
			}
			g := fact.Guest{ID: id, Name: id, Type: place.kind, Tool: place.tool}
			if place.tool == "proxmox" {
				proxmox = true
				if data, err := in.Host.ReadFile(ctx, file); err == nil {
					if name := parseName(string(data)); name != "" {
						g.Name = name
					}
				}
			}
			switch {
			case running[g.Type+"/"+id]:
				g.State = "running"
			case visible && !hidden(place.tool, place.kind):
				g.State = "stopped"
			}
			res.Facts = append(res.Facts, g)
		}
	}
	if denied {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "permission_denied", Message: "some lists of virtual machines are only readable by root; run with --sudo",
		})
	}
	if tooMany {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error", Message: "there are too many guests, some are missing",
		})
	}
	if len(res.Facts)+len(res.Diagnostics) == 0 {
		return res, collector.ErrAbsent
	}
	return res, nil
}

// hidden tells that the processes of a guest do not name it: Incus and LXD run
// their virtual machines in their own unit.
func hidden(tool, kind string) bool {
	return kind == vm && slices.Contains([]string{"incus", "lxd"}, tool)
}

// parseName reads the name in the configuration of Proxmox. What follows the first
// "[" is about snapshots.
func parseName(s string) string {
	for line := range strings.Lines(s) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			break
		}
		key, value, _ := strings.Cut(line, ":")
		if value = strings.TrimSpace(value); (key == "name" || key == "hostname") && plain.MatchString(value) {
			return value
		}
	}
	return ""
}
