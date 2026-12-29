package container

import (
	"slices"
	"strconv"
	"strings"

	"github.com/ArthurTab/boxray/internal/check"
)

// Checks describes what can be wrong with the containers of a runtime.
func Checks(runtime string) []check.Check {
	// is adds a condition to being one of them.
	is := func(wrong func(m *check.Machine, n check.Node) bool) func(*check.Machine, check.Node) bool {
		return func(m *check.Machine, n check.Node) bool {
			return strings.HasPrefix(n.ID, "container:"+runtime+"/") && wrong(m, n)
		}
	}
	return []check.Check{
		{
			Code: "container_restarting", Level: check.Critical,
			Message: "keeps stopping: it was waiting to be started again.",
			Fix:     "Read why it stops in its logs.",
			Node:    is(func(_ *check.Machine, n check.Node) bool { return n.State == "restarting" }),
		},
		{
			Code: "container_dead", Level: check.Critical,
			Message: "is dead and could not be removed.",
			Fix:     "Remove it by force. If that fails, restart its runtime, as something still uses its files.",
			Node:    is(func(_ *check.Machine, n check.Node) bool { return n.State == "dead" }),
		},
		{
			Code: "container_unhealthy", Level: check.Critical,
			Message: "is running, but its health check fails.",
			Fix:     "Look at its logs, and at the output of the check with docker inspect or podman inspect.",
			Node: is(func(_ *check.Machine, n check.Node) bool {
				return n.State == "running" && n.Attributes["health"] == "unhealthy"
			}),
		},
		{
			Code: "container_restarts", Level: check.Info,
			Message: "had to be started again several times since it was created.",
			Fix:     "Look in its logs for why it stopped, such as a lack of memory.",
			Node: is(func(_ *check.Machine, n check.Node) bool {
				times, _ := strconv.Atoi(n.Attributes["restarts"])
				return n.State == "running" && times >= 5
			}),
		},
		{
			Code: "container_controls_machine", Level: check.Info,
			Message: "can take control of the whole machine, as it has the socket of its container runtime, and visitors can reach it.",
			Fix:     "Put a proxy that only lets some requests through in front of the socket, or take the socket away if it is not needed.",
			Node: is(func(m *check.Machine, n check.Node) bool {
				reached := check.HasOpen(n) || slices.ContainsFunc(m.To(n), func(e check.Edge) bool { return e.Kind == "routes_to" })
				return reached && slices.ContainsFunc(strings.Split(n.Attributes["volumes"], ","), func(v string) bool {
					return strings.HasSuffix(v, "/docker.sock") || strings.HasSuffix(v, "/podman.sock")
				})
			}),
		},
	}
}

// AdminPage describes a platform whose page is open on its usual port, without TLS.
// Who controls the platform controls all that it runs.
func AdminPage(port uint16, images ...string) check.Check {
	return check.Check{
		Code: "platform_admin_open", Level: check.Warning,
		Message: "controls the containers of this machine, and its page is open to everyone without encryption.",
		Fix:     "Give it a domain with HTTPS or keep it in a VPN, then close its port.",
		Node: func(_ *check.Machine, n check.Node) bool {
			return check.IsImage(n, images...) && check.HasOpen(n, port)
		},
	}
}
