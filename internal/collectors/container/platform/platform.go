// Package platform names the containers that self-hosting platforms manage. Coolify,
// which says more, has its own collector.
package platform

import (
	"context"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/ArthurTab/boxray/internal/collector"
	"github.com/ArthurTab/boxray/internal/fact"
)

const (
	swarmService = "com.docker.swarm.service.name"
	directory    = "com.docker.compose.project.working_dir"
	dokkuApp     = "com.dokku.app-name"
)

// platform says how to recognise what one platform deployed. A name or a path is
// easy to imitate, by accident too, so its own container must be there as well,
// unless it has none.
type platform struct {
	name   string
	images []string // of its own container, without the registry and tag
	// resource returns what it calls a container, or "" for one of others.
	resource func(c fact.Container) (name, kind string)
}

// platforms are tried in this order. Portainer comes last: it is often used next
// to another one.
var platforms = []platform{
	{"dokku", nil, func(c fact.Container) (string, string) {
		return c.Labels[dokkuApp], "application" // the label is proof enough
	}},
	{"caprover", []string{"caprover/caprover"}, func(c fact.Container) (string, string) {
		name, ok := strings.CutPrefix(c.Labels[swarmService], "srv-captain--")
		if !ok {
			return "", ""
		}
		return name, "application"
	}},
	{"dokploy", []string{"dokploy/dokploy"}, func(c fact.Container) (string, string) {
		if name, ok := under(c, "/etc/dokploy/compose"); ok {
			return name, "compose"
		}
		// Its own services are there too, such as dokploy-postgres.
		name := c.Labels[swarmService]
		onNetwork := slices.ContainsFunc(c.Networks, func(n fact.Network) bool { return n.Name == "dokploy-network" })
		if name == "" || !onNetwork || name == "dokploy" || strings.HasPrefix(name, "dokploy-") {
			return "", ""
		}
		return name, "application"
	}},
	{"casaos", nil, func(c fact.Container) (string, string) {
		name, _ := under(c, "/var/lib/casaos/apps") // runs without a container
		return name, "application"
	}},
	{"portainer", []string{"portainer/portainer-ce", "portainer/portainer-ee"}, func(c fact.Container) (string, string) {
		if _, ok := under(c, "/data/compose"); !ok {
			return "", ""
		}
		return c.Project, "stack" // the directory has a number for a name
	}},
}

// under returns the name of the directory below parent that a Compose project is in.
func under(c fact.Container, parent string) (name string, ok bool) {
	rest, ok := strings.CutPrefix(path.Clean(c.Labels[directory]), parent+"/")
	if !ok {
		return "", false
	}
	name, _, _ = strings.Cut(rest, "/")
	return name, true
}

type Collector struct{}

func New() Collector { return Collector{} }

func (Collector) Info() collector.Info {
	return collector.Info{Name: "platform", Summary: "What Dokploy, CapRover, Dokku, CasaOS and Portainer deployed", Phase: collector.Service}
}

// Collect only looks at containers that are already known. The databases of these
// platforms hold the credentials of everything they deploy.
func (Collector) Collect(_ context.Context, in collector.Input) (collector.Result, error) {
	var res collector.Result
	var containers []fact.Container
	for _, f := range in.Known {
		// Those that a user runs without root cannot be managed by a platform of root.
		if c, ok := f.(fact.Container); ok && c.User == "" {
			containers = append(containers, c)
		}
	}
	here := map[string]bool{}
	for _, p := range platforms {
		here[p.name] = p.images == nil || slices.ContainsFunc(containers, func(c fact.Container) bool {
			return slices.ContainsFunc(p.images, func(image string) bool { return isImage(c.Image, image) })
		})
	}
	odd := false
	for _, c := range containers {
		if c.Labels["coolify.managed"] == "true" {
			continue
		}
		for _, p := range platforms {
			if !here[p.name] {
				continue
			}
			name, kind := p.resource(c)
			if name == "" {
				continue
			}
			if !plain.MatchString(name) {
				odd = true
				continue
			}
			res.Facts = append(res.Facts, fact.Deployment{
				At: fact.Ref{Kind: fact.RefContainer, ID: c.ID}, By: p.name, Resource: name, Type: kind,
			})
			break
		}
	}
	if odd {
		res.Diagnostics = append(res.Diagnostics, collector.Diagnostic{
			Level: collector.LevelWarning, Code: "parse_error",
			Message: "some labels of containers do not look like names and were ignored",
		})
	}
	if len(res.Facts)+len(res.Diagnostics) == 0 {
		return res, collector.ErrAbsent
	}
	return res, nil
}

// plain is what these platforms accept as a name. Anyone can set labels.
var plain = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)

// isImage tells whether "docker.io/portainer/portainer-ce:lts@sha256:..." is
// "portainer/portainer-ce".
func isImage(image, want string) bool {
	image, _, _ = strings.Cut(image, "@")
	if i := strings.LastIndexByte(image, ':'); i > strings.LastIndexByte(image, '/') {
		image = image[:i]
	}
	return image == want || strings.HasSuffix(image, "/"+want)
}
