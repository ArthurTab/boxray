// Package docker lists the containers of the Docker daemon.
package docker

import (
	"context"
	"path"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/container"
	"github.com/ArthurTab/boxray/internal/host"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "docker", Summary: "Docker containers, their ports and networks", Phase: collector.Base}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	rootless, err := container.Rootless(ctx, in.Host, "docker")
	if err != nil {
		return rootless, err
	}
	res, err := system(ctx, in)
	return res.Merge(err, rootless)
}

// system lists the containers of the daemon that runs as root.
func system(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	// The package podman-docker provides a docker that is Podman, and makes its
	// socket that of Podman: asking would start it.
	if _, err := in.Host.ReadFile(ctx, "/usr/lib/tmpfiles.d/podman-docker.conf"); err == nil {
		return res, collector.ErrAbsent
	}
	// So does an administrator who links one socket to the other.
	link, err := in.Host.Run(ctx, host.Command{Args: []string{"readlink", "-f", "/var/run/docker.sock"}})
	if err == nil && path.Base(strings.TrimSpace(string(link.Stdout))) == "podman.sock" {
		return res, collector.ErrAbsent
	}
	if stopped(ctx, in.Host) {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "not_running",
			Message: "the Docker daemon is stopped, and asking it for its containers would start it",
		})
		return res, nil
	}
	// The socket is explicit because docker would otherwise follow DOCKER_HOST or
	// the current context of the user, which may be another machine.
	return container.Inspect(ctx, in.Host, "docker", "--host", "unix:///var/run/docker.sock")
}

// stopped tells whether systemd holds the socket of a daemon that is not running.
// Any connection to that socket would start the daemon, and with it containers.
// Without systemd, or without that socket, connecting starts nothing.
func stopped(ctx context.Context, h host.Host) bool {
	out, err := h.Run(ctx, host.Command{Args: []string{
		"systemctl", "show", "--no-pager", "-p", "Id,ActiveState", "--", "docker.service", "docker.socket",
	}})
	if err != nil || out.ExitCode != 0 {
		return false
	}
	active := func(unit string) bool {
		for block := range strings.SplitSeq(string(out.Stdout), "\n\n") {
			lines := strings.Split(strings.TrimSpace(block), "\n")
			if slices.Contains(lines, "Id="+unit) {
				return slices.ContainsFunc(lines, func(l string) bool {
					return l == "ActiveState=active" || l == "ActiveState=activating" || l == "ActiveState=reloading"
				})
			}
		}
		return false
	}
	return active("docker.socket") && !active("docker.service")
}
