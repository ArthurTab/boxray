package host

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// policy maps each program boxray may run to a check of its arguments. The
// check is a function because a subcommand prefix is not enough: `ss -K` closes
// sockets, and `docker cp` can write into a container.
//
// Allowed commands must never read standard input, whatever their arguments: the
// sudo password may still be there. See setUpSudo.
//
// Commands are repeated here rather than imported from the collectors: this list
// is what gets reviewed. Adding an entry is a security-relevant change: see
// .agents/docs/security.md.
var policy = map[string]func(args []string) bool{
	"ps": exactly(
		"-e -o pid=,ppid=,user:64=,cgroup:512=,comm=",
		"-o pid=,ppid=,user=,comm=", // BusyBox
	),
	"ss": exactly("-H -a -n -t -u -p"),
	"ip": exactly("-o addr show"),
	"systemctl": exactly(
		"show --no-pager -p Id,LoadState,SubState,MainPID,Triggers -- *.service *.socket *.timer",
		"show --no-pager -p Id,ActiveState -- docker.service docker.socket",
	),
	"docker": func(args []string) bool {
		return exactly("--host unix:///var/run/docker.sock ps -aq --no-trunc")(args) || isContainerInspect(args) || isContainerRead(args)
	},
	"sh": func(args []string) bool {
		return slices.Equal(args, []string{"-c", NamespaceSocketsScript})
	},
}

// exactly allows these argument lists, written with single spaces.
func exactly(allowed ...string) func([]string) bool {
	return func(args []string) bool {
		return slices.ContainsFunc(allowed, func(a string) bool { return slices.Equal(args, strings.Fields(a)) })
	}
}

// NamespaceSocketsScript lists the sockets of each container that has its own
// network namespace. A script, because one command per container would be slow
// over SSH. It prints "@ " and the cgroup of one process of the namespace, then
// the output of ss. It needs root to look at the processes of other users.
//
// It prints "!" when it cannot enter a namespace, then tries again with the next
// process of that namespace: the first one may just have exited. It prints
// "!limit" when it stops early: each ss reads all of /proc, and a user could
// create namespaces until the collector runs out of time.
//
// `[ -ef ]` skips the processes of the machine's own namespace, usually most of
// them, without starting a program for each.
const NamespaceSocketsScript = `command -v nsenter >/dev/null || exit 127
for d in /proc/[0-9]*; do
	[ "$d/ns/net" -ef /proc/self/ns/net ] && continue
	ns=$(readlink "$d/ns/net") || continue
	case $seen in *" $ns "*) continue ;; esac
	grep -qE '[0-9a-f]{64}' "$d/cgroup" || continue
	cgroup=$(tr '\n' ',' < "$d/cgroup") &&
		sockets=$(nsenter --net="$d/ns/net" ss -H -a -n -t -u -p) || { echo '!'; continue; }
	seen="$seen $ns "; count=$((count + 1))
	[ "$count" -gt 500 ] && { echo '!limit'; break; }
	printf '@ %s\n%s\n' "$cgroup" "$sockets"
done 2>/dev/null
:`

// ContainerInspectFormat asks docker for the fields boxray needs and no others,
// so that environment variables and labels, which hold secrets, never leave the
// machine.
const ContainerInspectFormat = `{"id":{{json .Id}},"name":{{json .Name}},"image":{{json .Config.Image}},` +
	`"state":{{json .State.Status}},"pid":{{json .State.Pid}},"network_mode":{{json .HostConfig.NetworkMode}},` +
	`"project":{{json (index .Config.Labels "com.docker.compose.project")}},` +
	`"service":{{json (index .Config.Labels "com.docker.compose.service")}},` +
	`"ports":{{json .NetworkSettings.Ports}},"networks":{{json .NetworkSettings.Networks}}}`

// isContainerRead allows copying out of a container only: the final "-", as the
// destination, is standard output.
func isContainerRead(args []string) bool {
	if len(args) != 6 || !slices.Equal(args[:4], []string{"--host", "unix:///var/run/docker.sock", "cp", "-L"}) {
		return false
	}
	id, name, ok := strings.Cut(args[4], ":")
	return ok && containerID.MatchString(id) && strings.HasPrefix(name, "/") && args[5] == "-"
}

var containerID = regexp.MustCompile(`^[0-9a-f]{64}$`)

func isContainerInspect(args []string) bool {
	want := []string{"--host", "unix:///var/run/docker.sock", "inspect", "--type", "container", "--format", ContainerInspectFormat, "--"}
	if len(args) <= len(want) || !slices.Equal(args[:len(want)], want) {
		return false
	}
	return !slices.ContainsFunc(args[len(want):], func(id string) bool { return !containerID.MatchString(id) })
}

// The transport itself runs these, besides `true` to test sudo and `ls` to list
// a directory. They are constants: values are passed as arguments, never put
// into the script.
const (
	// probeScript prints one value per line, then the os-release file. It is the
	// first command sent, and must contain a newline: a csh login shell, where
	// quote is unsafe, fails on it before any value of the target is sent.
	probeScript = `uname -s; uname -n; uname -r; uname -m; id -u
cat /etc/os-release 2>/dev/null || cat /usr/lib/os-release 2>/dev/null || :`

	// readScript prints at most $2 bytes of the regular file $1. It refuses
	// kernel file systems by path, then by type: see checkPath and kernelFS.
	// Only stat of GNU and BusyBox know the type.
	//
	// Someone who replaces the file between the checks and head can still have
	// another one read. The shell cannot prevent it; timeout limits the harm, as
	// killing sudo from here would leave head behind.
	readScript = `case $(readlink -f -- "$1") in /proc/*|/sys/*|/dev/*) exit 3 ;; esac
case $(stat -L -f -c %t -- "$1" 2>/dev/null) in 9fa0|62656572|74726163|64626720) exit 3 ;; esac
if [ -e "$1" ] && [ ! -f "$1" ]; then exit 3; fi
command -v timeout >/dev/null && exec timeout 30 head -c "$2" -- "$1"
exec head -c "$2" -- "$1"`
)

// CheckPolicy returns an error unless argv may run on the target. Run applies it;
// it is exported for the fake host, so that tests notice a missing entry.
func CheckPolicy(argv []string) error {
	if len(argv) == 0 {
		return fmt.Errorf("empty command: %w", ErrNotAllowed)
	}
	if allowed := policy[argv[0]]; allowed == nil || !allowed(argv[1:]) {
		// The program name only: arguments could hold a secret.
		return fmt.Errorf("run %s: %w", argv[0], ErrNotAllowed)
	}
	return nil
}
