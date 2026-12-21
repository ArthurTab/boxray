// Package docker lists the containers of the Docker daemon.
package docker

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "docker", Summary: "Docker containers, their ports and networks", Phase: collector.Base}
}

func (Collector) Collect(ctx context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	list, err := in.Host.Run(ctx, host.Command{Args: []string{"docker", "ps", "-aq", "--no-trunc"}, Privileged: true})
	if errors.Is(err, fs.ErrNotExist) {
		return res, collector.ErrAbsent
	}
	if err != nil {
		return res, err
	}
	if list.ExitCode != 0 {
		return res, failure(list)
	}
	ids := strings.Fields(string(list.Stdout))
	if len(ids) == 0 {
		return res, nil
	}

	inspect := []string{"docker", "inspect", "--type", "container", "--format", host.ContainerInspectFormat, "--"}
	out, err := in.Host.Run(ctx, host.Command{Args: append(inspect, ids...), Privileged: true})
	if err != nil {
		return res, err
	}
	facts, bad := parse(out.Stdout)
	res.Facts = facts
	// A container removed since the first command is an error to docker, which
	// still describes the others.
	if out.ExitCode != 0 && !strings.Contains(string(out.Stderr), "No such container") {
		return res, failure(out)
	}
	if bad > 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error",
			Message: fmt.Sprintf("docker inspect: %d containers were not understood", bad),
		})
	}
	return res, nil
}

func failure(out host.Output) error {
	if strings.Contains(strings.ToLower(string(out.Stderr)), "permission denied") {
		return fmt.Errorf("docker: %w", fs.ErrPermission)
	}
	return fmt.Errorf("docker: exit code %d", out.ExitCode)
}

// container is one line printed with host.ContainerInspectFormat.
type container struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Image       string `json:"image"`
	State       string `json:"state"`
	PID         int    `json:"pid"`
	NetworkMode string `json:"network_mode"`
	Project     string `json:"project"` // null without Compose
	Service     string `json:"service"`
	Ports       map[string][]struct {
		HostIP   string `json:"HostIp"`
		HostPort string `json:"HostPort"`
	} `json:"ports"` // "8080/tcp" to null when it is not published
	Networks map[string]struct {
		IPAddress string
		Aliases   []string
		DNSNames  []string // since Docker 25: aliases, name and short ID
	} `json:"networks"`
}

func parse(data []byte) (facts []fact.Fact, bad int) {
	for line := range strings.Lines(string(data)) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var c container
		if err := json.Unmarshal([]byte(line), &c); err != nil || c.ID == "" {
			bad++
			continue
		}
		f := fact.Container{
			ID:      c.ID,
			Name:    strings.TrimPrefix(c.Name, "/"),
			Image:   c.Image,
			Runtime: "docker",
			State:   c.State,
			PID:     c.PID,
			Project: c.Project,
			Service: c.Service,
			HostNet: c.NetworkMode == "host",
		}
		for port, bindings := range c.Ports {
			number, protocol, _ := strings.Cut(port, "/")
			inside, err := strconv.ParseUint(number, 10, 16)
			for _, b := range bindings {
				outside, err2 := strconv.ParseUint(b.HostPort, 10, 16)
				if err != nil || err2 != nil {
					continue // not bound yet
				}
				f.Ports = append(f.Ports, fact.PortMapping{
					HostIP: b.HostIP, HostPort: uint16(outside), ContainerPort: uint16(inside), Protocol: protocol,
				})
			}
		}
		slices.SortFunc(f.Ports, func(a, b fact.PortMapping) int {
			return cmp.Or(cmp.Compare(a.HostPort, b.HostPort), cmp.Compare(a.Protocol, b.Protocol), cmp.Compare(a.HostIP, b.HostIP))
		})
		for _, name := range slices.Sorted(maps.Keys(c.Networks)) {
			n := c.Networks[name]
			aliases := slices.Concat(n.Aliases, n.DNSNames)
			slices.Sort(aliases)
			f.Networks = append(f.Networks, fact.Network{Name: name, IP: n.IPAddress, Aliases: slices.Compact(aliases)})
		}
		facts = append(facts, f)
	}
	return facts, bad
}
