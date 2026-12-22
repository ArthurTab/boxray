// Package container describes the containers of Docker, and of Podman which imitates it.
package container

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/collector/env"
	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// batch keeps the IDs of one command below the 128 KiB that Linux allows for an
// argument: over SSH, the whole command line is one.
const batch = 1000

// Inspect describes all containers of a runtime with the command line
// of Docker, which that of Podman imitates.
func Inspect(ctx context.Context, h host.Host, runtime string, options ...string) (collector.Result, error) {
	var res collector.Result
	command := append([]string{runtime}, options...)
	list, err := h.Run(ctx, host.Command{Args: slices.Concat(command, []string{"ps", "-aq", "--no-trunc"}), Privileged: true})
	if errors.Is(err, fs.ErrNotExist) {
		return res, collector.ErrAbsent
	}
	if err != nil {
		return res, err
	}
	if list.ExitCode != 0 {
		return res, failure(runtime, list)
	}

	inspect := []string{"inspect", "--type", "container", "--format", host.ContainerInspectFormat, "--"}
	bad := 0
	for ids := range slices.Chunk(strings.Fields(string(list.Stdout)), batch) {
		out, err := h.Run(ctx, host.Command{Args: slices.Concat(command, inspect, ids), Privileged: true})
		if err != nil {
			return res, err
		}
		facts, n := parseContainers(out.Stdout, runtime)
		res.Facts = append(res.Facts, facts...)
		bad += n
		// A container removed since the first command is an error, but the command
		// still describes the others.
		if out.ExitCode != 0 && !strings.Contains(strings.ToLower(string(out.Stderr)), "no such container") {
			return res, failure(runtime, out)
		}
	}
	if bad > 0 {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error",
			Message: fmt.Sprintf("%s inspect: %d containers were not fully understood", runtime, bad),
		})
	}
	return res, nil
}

func failure(runtime string, out host.Output) error {
	if strings.Contains(strings.ToLower(string(out.Stderr)), "permission denied") {
		return fmt.Errorf("%s: %w", runtime, fs.ErrPermission)
	}
	return fmt.Errorf("%s: exit code %d", runtime, out.ExitCode)
}

// containerLine is one line printed with host.ContainerInspectFormat.
type containerLine struct {
	ID          string                      `json:"id"`
	Name        string                      `json:"name"`
	Image       string                      `json:"image"`
	State       string                      `json:"state"`
	PID         int                         `json:"pid"`
	NetworkMode string                      `json:"network_mode"`
	Project     string                      `json:"project"` // null without Compose
	Service     string                      `json:"service"`
	Health      string                      `json:"health"`
	Restarts    int                         `json:"restarts"`
	Mounts      []containerMount            `json:"mounts"` // after a null
	Ports       containerPorts              `json:"ports"`
	Networks    map[string]containerNetwork `json:"networks"`
	Labels      map[string]string           `json:"labels"`
	Env         []string                    `json:"env"`
}

type containerMount struct {
	Type   string `json:"type"`
	Name   string `json:"name"`
	Source string `json:"source"`
}

// containerPorts maps "8080/tcp" to null when it is not published.
type containerPorts map[string][]struct {
	HostIP   string `json:"HostIp"`
	HostPort string `json:"HostPort"`
}

type containerNetwork struct {
	IPAddress string
	Aliases   []string
	DNSNames  []string // since Docker 25: aliases, name and short ID
}

func parseContainers(data []byte, runtime string) (facts []fact.Fact, bad int) {
	for line := range strings.Lines(string(data)) {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var c containerLine
		if err := json.Unmarshal([]byte(line), &c); err != nil || c.ID == "" {
			bad++
			continue
		}
		more, ok := describeContainer(c, runtime)
		if !ok {
			bad++
		}
		facts = append(facts, more...)
	}
	return facts, bad
}

// describeContainer returns a container and what its environment names. ok is false
// if some of its ports were not understood.
func describeContainer(c containerLine, runtime string) (facts []fact.Fact, ok bool) {
	f := fact.Container{
		ID:      c.ID,
		Name:    strings.TrimPrefix(c.Name, "/"),
		Image:   c.Image,
		Runtime: runtime,
		State:   c.State,
		PID:     c.PID,
		Project: c.Project,
		Service: c.Service,
		HostNet: c.NetworkMode == "host",
	}
	if slices.Contains([]string{"starting", "healthy", "unhealthy"}, c.Health) {
		f.Health = c.Health
	}
	f.Restarts = max(0, c.Restarts)
	for _, m := range c.Mounts {
		if name := volume(m.Type, m.Name, m.Source); name != "" && len(f.Volumes) < maxVolumes {
			f.Volumes = append(f.Volumes, name)
		}
	}
	slices.Sort(f.Volumes)
	f.Volumes = slices.Compact(f.Volumes)
	f.NetOf, _ = strings.CutPrefix(c.NetworkMode, "container:")
	if f.NetOf == c.NetworkMode {
		f.NetOf = ""
	}
	understood := true
	for port, bindings := range c.Ports {
		number, protocol, _ := strings.Cut(port, "/")
		inside, err := strconv.ParseUint(number, 10, 16)
		if err == nil && protocol == "tcp" {
			f.Exposed = append(f.Exposed, uint16(inside))
		}
		for _, b := range bindings {
			if b.HostPort == "" {
				continue // not bound yet
			}
			outside, err2 := strconv.ParseUint(b.HostPort, 10, 16)
			if err != nil || err2 != nil {
				understood = false
				continue
			}
			f.Ports = append(f.Ports, fact.PortMapping{
				HostIP: b.HostIP, HostPort: uint16(outside), ContainerPort: uint16(inside), Protocol: protocol,
			})
		}
	}
	slices.SortFunc(f.Ports, func(a, b fact.PortMapping) int {
		return cmp.Or(cmp.Compare(a.HostPort, b.HostPort), cmp.Compare(a.Protocol, b.Protocol), cmp.Compare(a.HostIP, b.HostIP))
	})
	slices.Sort(f.Exposed)
	delete(c.Labels, "_") // see host.ContainerInspectFormat
	for key, value := range c.Labels {
		if strings.HasSuffix(strings.ToLower(key), ".rule") {
			c.Labels[key] = cleanRule(value)
		}
	}
	if len(c.Labels) > 0 {
		f.Labels = c.Labels
	}
	for _, name := range slices.Sorted(maps.Keys(c.Networks)) {
		n := c.Networks[name]
		aliases := slices.Concat(n.Aliases, n.DNSNames)
		slices.Sort(aliases)
		f.Networks = append(f.Networks, fact.Network{Name: name, IP: n.IPAddress, Aliases: slices.Compact(aliases)})
	}
	facts = append(facts, f)
	if f.PID != 0 {
		vantage := f.ID
		if f.HostNet {
			vantage = ""
		}
		facts = append(facts, env.Dependencies(fact.Ref{Kind: fact.RefContainer, ID: f.ID}, vantage, c.Env)...)
	}
	return facts, understood
}

const maxVolumes = 50

var (
	volumeName = regexp.MustCompile(`^[A-Za-z0-9][\w.-]{0,127}$`)
	anonymous  = regexp.MustCompile(`^[0-9a-f]{64}$`)
	mountPath  = regexp.MustCompile(`^/[\p{L}\p{N} _./@:+~-]{0,250}$`)
)

// volume names what a container keeps its data in, or returns "" for what has no
// name to speak of.
func volume(kind, name, source string) string {
	switch {
	case kind == "volume" && volumeName.MatchString(name) && !anonymous.MatchString(name):
		return name
	case kind == "bind" && mountPath.MatchString(source):
		return source
	}
	return ""
}

var (
	matcher      = regexp.MustCompile("([A-Za-z]+)\\s*\\((?:\\s*(?:`[^`]*`|\"[^\"]*\"|'[^']*')\\s*,?)*\\s*\\)")
	betweenRules = regexp.MustCompile(`^[\s()&|!]*$`)
)

// cleanRule empties the matchers of a Traefik rule that are not about hosts and
// paths: Header(`X-Key`, `...`) can hold a secret. It returns nothing for a rule
// that it does not understand.
func cleanRule(rule string) string {
	if !betweenRules.MatchString(matcher.ReplaceAllString(rule, "")) {
		return ""
	}
	return matcher.ReplaceAllStringFunc(rule, func(m string) string {
		name, _, _ := strings.Cut(m, "(")
		switch strings.ToLower(strings.TrimSpace(name)) {
		case "host", "hostsni", "path", "pathprefix":
			return m
		}
		return name + "()"
	})
}
