// Package podman lists the containers that root runs with Podman.
package podman

import (
	"context"
	"errors"
	"fmt"
	"io/fs"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/container"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "podman", Summary: "Podman containers, and for those of root their ports and networks", Phase: collector.Base}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	rootless, err := container.Rootless(ctx, in.Host, "podman")
	if err != nil {
		return rootless, err
	}
	res, err := system(ctx, in)
	return res.Merge(err, rootless)
}

// system only runs podman if it already ran since the machine started, which
// this file proves: the first command creates directories, a database and locks.
// As another user than root, it would create those of that user.
func system(ctx context.Context, in collector.Input) (collector.Result, error) {
	_, err := in.Host.ReadFile(ctx, "/run/libpod/alive")
	if errors.Is(err, fs.ErrNotExist) {
		return collector.Result{}, collector.ErrAbsent
	}
	if err == nil && !in.Host.Info().Elevated {
		err = fmt.Errorf("podman: %w", fs.ErrPermission)
	}
	if err != nil {
		return collector.Result{}, err
	}
	// CONTAINER_HOST or containers.conf can point to another machine.
	return container.Inspect(ctx, in.Host, "podman", "--remote=false")
}
