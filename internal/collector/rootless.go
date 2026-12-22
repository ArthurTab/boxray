package collector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/fact"
	"github.com/ArthurTab/boxray/internal/host"
)

// maxRootless limits the containers of all users together: each takes a round
// trip, and users make as many as they like.
const maxRootless = 100

// Their files are small. Larger ones are only meant to exhaust the memory.
const (
	maxDockerConfig = 256 << 10
	maxPodmanList   = 2 << 20
)

// RootlessContainers describes the containers that users run without root. It reads
// the files of the runtime: running its command as that user would create files,
// and its socket can be anything that the user put there.
//
// These files say what their owner wants. That is why the graph and Instances only
// believe a PID when the parent process belongs to that user, and why the name of
// the user goes before every identifier: nothing can be mistaken for what root runs.
func RootlessContainers(ctx context.Context, h host.Host, runtime string) (res Result, err error) {
	sessions, err := h.Glob(ctx, "/run/user/*")
	if err != nil {
		return res, nil // nobody has a session, or no systemd
	}
	users, err := Users(ctx, h)
	if err != nil {
		return res, nil
	}
	list := dockerContainers
	if runtime == "podman" {
		list = podmanContainers
	}
	left, bad := maxRootless, 0
	for _, u := range users {
		if u.UID == "0" || !slices.Contains(sessions, "/run/user/"+u.UID) {
			continue
		}
		found, n := list(ctx, h, u, &left)
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		bad += n
		for _, c := range found {
			facts, ok := describeContainer(c, runtime)
			if !ok {
				bad++
			}
			res.Facts = append(res.Facts, ofUser(facts, u.Name)...)
		}
	}
	if left <= 0 {
		bad++
	}
	if bad > 0 {
		res.Diagnostics = append(res.Diagnostics, Diagnostic{
			Level: LevelWarning, Code: "parse_error",
			Message: "some containers that users run without root could not be read",
		})
	}
	if runtime == "podman" && len(res.Facts) > 0 {
		res.Diagnostics = append(res.Diagnostics, Diagnostic{
			Level: LevelInfo, Code: "unresolved_value",
			Message: fmt.Sprintf("the ports and networks of %d containers that users run without root are not known", len(res.Facts)),
		})
	}
	return res, nil
}

// Merge adds what other found. ErrAbsent of one is not that of both.
func (r Result) Merge(err error, other Result) (Result, error) {
	r.Facts = append(r.Facts, other.Facts...)
	r.Diagnostics = append(r.Diagnostics, other.Diagnostics...)
	if errors.Is(err, ErrAbsent) && len(r.Facts)+len(r.Diagnostics) > 0 {
		err = nil
	}
	return r, err
}

// dockerContainers reads what a rootless Docker saves of each container.
//
// ponytail: only the default data directory. Another one is in the configuration
// or the arguments of the daemon.
func dockerContainers(ctx context.Context, h host.Host, u User, left *int) (found []containerLine, bad int) {
	dirs, err := h.Glob(ctx, path.Join(u.Home, ".local/share/docker/containers/*"))
	if err != nil {
		return nil, 0 // most users have none, and some homes are closed
	}
	for _, dir := range dirs {
		if *left--; *left < 0 {
			break
		}
		data, err := h.ReadFile(ctx, dir+"/config.v2.json")
		if err != nil {
			bad++
			continue
		}
		var c struct {
			ID, Name     string
			RestartCount int
			State        struct {
				Running, Paused, Restarting, Dead bool
				Pid                               int
				Health                            *struct{ Status string }
			}
			Config struct {
				Image        string
				Env          []string
				Labels       map[string]string
				ExposedPorts map[string]struct{}
			}
			NetworkSettings struct {
				Networks map[string]struct{ Aliases, DNSNames []string }
			}
			MountPoints map[string]struct{ Type, Name, Source string }
		}
		var ports struct {
			NetworkSettings struct {
				Ports containerPorts
			}
		}
		if len(data) > maxDockerConfig || json.Unmarshal(data, &c) != nil || json.Unmarshal(data, &ports) != nil || c.ID != path.Base(dir) {
			bad++
			continue
		}
		line := containerLine{
			ID: c.ID, Name: c.Name, Image: c.Config.Image, State: "exited", Restarts: c.RestartCount,
			Project: c.Config.Labels["com.docker.compose.project"], Service: c.Config.Labels["com.docker.compose.service"],
			Ports: ports.NetworkSettings.Ports, Networks: map[string]containerNetwork{},
		}
		switch {
		case c.State.Dead:
			line.State = "dead"
		case c.State.Restarting:
			line.State = "restarting"
		case c.State.Paused:
			line.State, line.PID = "paused", c.State.Pid
		case c.State.Running:
			line.State, line.PID = "running", c.State.Pid
		}
		if c.State.Health != nil {
			line.Health = c.State.Health.Status
		}
		for name, n := range c.NetworkSettings.Networks {
			line.Networks[name] = containerNetwork{Aliases: n.Aliases, DNSNames: n.DNSNames}
		}
		for _, m := range c.MountPoints {
			line.Mounts = append(line.Mounts, containerMount{Type: m.Type, Name: m.Name, Source: m.Source})
		}
		for _, name := range []string{"com.dokku.app-name", "com.docker.compose.project.working_dir"} {
			if value := c.Config.Labels[name]; value != "" {
				if line.Labels == nil {
					line.Labels = map[string]string{}
				}
				line.Labels[name] = value
			}
		}
		for _, entry := range c.Config.Env {
			if HoldsAddress(entry) {
				line.Env = append(line.Env, entry)
			}
		}
		found = append(found, line)
	}
	return found, bad
}

// podmanContainers reads the list of containers that the storage of a user has,
// and the PID of those that run.
func podmanContainers(ctx context.Context, h host.Host, u User, left *int) (found []containerLine, bad int) {
	data, err := h.ReadFile(ctx, path.Join(u.Home, ".local/share/containers/storage/overlay-containers/containers.json"))
	if err != nil {
		return nil, 0
	}
	var list []struct {
		ID       string   `json:"id"`
		Names    []string `json:"names"`
		Metadata string   `json:"metadata"` // JSON again
	}
	if len(data) > maxPodmanList || json.Unmarshal(data, &list) != nil {
		return nil, 1
	}
	for _, c := range list {
		if *left--; *left < 0 {
			break
		}
		var m struct {
			Image string `json:"image-name"`
			Name  string `json:"name"`
		}
		if !anonymous.MatchString(c.ID) || json.Unmarshal([]byte(c.Metadata), &m) != nil {
			bad++
			continue
		}
		line := containerLine{ID: c.ID, Name: m.Name, Image: m.Image, State: "exited"}
		pid, err := h.ReadFile(ctx, "/run/user/"+u.UID+"/containers/overlay-containers/"+c.ID+"/userdata/pidfile")
		if err == nil {
			if line.PID, err = strconv.Atoi(strings.TrimSpace(string(pid))); err == nil {
				line.State = "running"
			}
		}
		found = append(found, line)
	}
	return found, bad
}

// ofUser puts the name of the user before what identifies a container. Addresses
// are dropped: they are in a network that the machine is not on.
func ofUser(facts []fact.Fact, user string) []fact.Fact {
	own := func(name string) string {
		if name == "" {
			return ""
		}
		return user + "/" + name
	}
	for i, f := range facts {
		switch f := f.(type) {
		case fact.Container:
			f.User, f.ID, f.Project, f.NetOf = user, own(f.ID), own(f.Project), own(f.NetOf)
			f.HostNet = false // that of the user, not of the machine
			for j := range f.Networks {
				f.Networks[j].Name, f.Networks[j].IP = own(f.Networks[j].Name), ""
			}
			facts[i] = f
		case fact.Dependency:
			f.From.ID, f.To.Vantage = own(f.From.ID), own(f.To.Vantage)
			facts[i] = f
		}
	}
	return facts
}
