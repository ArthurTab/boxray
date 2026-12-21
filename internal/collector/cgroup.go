package collector

import (
	"regexp"
	"strings"
)

// containerCgroup finds the ID in "docker-<id>.scope", "/docker/<id>",
// "libpod-<id>.scope" or "slice:cri-containerd:<id>", but not in "libpod-conmon-<id>.scope", which holds the
// monitor that Podman runs outside the container.
var containerCgroup = regexp.MustCompile(`(?:^|[^n]-|[/:])([0-9a-f]{64})(?:$|[./,])`)

// CgroupOwner returns the container or, failing that, the systemd unit that a
// process belongs to. cgroup is the content of /proc/<pid>/cgroup with its lines
// joined by commas, as ps prints it.
func CgroupOwner(cgroup string) (unit, containerID string) {
	if m := containerCgroup.FindStringSubmatch(cgroup); m != nil {
		return "", m[1] // the first: nested containers belong to the outer one
	}
	for entry := range strings.SplitSeq(cgroup, ",") {
		// hierarchy:controllers:path
		parts := strings.SplitN(entry, ":", 3)
		if len(parts) != 3 {
			continue
		}
		for name := range strings.SplitSeq(parts[2], "/") {
			// The first unit is the one the system manager knows. Below
			// user@1000.service come the units of the user's own manager.
			if strings.HasSuffix(name, ".service") || strings.HasSuffix(name, ".scope") {
				return name, ""
			}
		}
	}
	return "", ""
}
