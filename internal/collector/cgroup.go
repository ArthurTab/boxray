package collector

import (
	"regexp"
	"strings"
)

// containerCgroup finds the ID in "docker-<id>.scope", "/docker/<id>",
// "libpod-<id>.scope" or "slice:cri-containerd:<id>", but not in "libpod-conmon-<id>.scope", which holds the
// monitor that Podman runs outside the container.
var containerCgroup = regexp.MustCompile(`(?:^|[^n]-|[/:])([0-9a-f]{64})(?:$|[./,])`)

// guestCgroup finds the name in "/lxc.payload.web/", "/lxc/101/", as on Proxmox,
// "/machine-qemu\x2d1\x2dweb.scope" and "/qemu.slice/100.scope".
var guestCgroup = regexp.MustCompile(`:/(?:(?:[^,]*/)?lxc\.payload\.([^/,]+)|lxc/([^/,]+)|(?:[^,]*/)?machine-qemu\\x2d\d+\\x2d([^/,]+)\.scope|qemu\.slice/(\d+)\.scope)(?:/|,|$)`)

// CgroupGuest returns the virtual machine or system container that a process belongs
// to, as in fact.Process. What runs inside has units and containers of its own,
// which are not those of the machine: ask this before CgroupOwner.
func CgroupGuest(cgroup string) string {
	cgroup, _, _ = strings.Cut(cgroup, "/user@")
	m := guestCgroup.FindStringSubmatch(cgroup)
	switch {
	case m == nil:
		return ""
	case m[1]+m[2] != "":
		return "container/" + m[1] + m[2]
	}
	return "vm/" + strings.ReplaceAll(m[3], `\x2d`, "-") + m[4]
}

// loginCgroup finds "/user.slice/user-1000.slice/session-3.scope".
var loginCgroup = regexp.MustCompile(`:/user\.slice/user-\d+\.slice/session-[^/,]+\.scope(?:,|$)`)

// CgroupSession tells whether a process belongs to the session of someone who logged
// in. The services of a user are elsewhere, and start again after a reboot.
func CgroupSession(cgroup string) bool { return loginCgroup.MatchString(cgroup) }

// CgroupOwner returns the container or, failing that, the systemd unit that a
// process belongs to. cgroup is the content of /proc/<pid>/cgroup with its lines
// joined by commas, as ps prints it.
func CgroupOwner(cgroup string) (unit, containerID string) {
	// Below user@1000.service, users name cgroups as they like, even after the
	// container of someone else. Rootless containers are recognised by their PID.
	cgroup, _, _ = strings.Cut(cgroup, "/user@")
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
			// Not services: someone's login session, and the monitor of a Podman
			// container, named after its ID.
			if strings.HasPrefix(name, "session-") || strings.HasPrefix(name, "libpod-conmon-") {
				return "", ""
			}
			if strings.HasSuffix(name, ".service") || strings.HasSuffix(name, ".scope") {
				return name, ""
			}
		}
	}
	return "", ""
}
