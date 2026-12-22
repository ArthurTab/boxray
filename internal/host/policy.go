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
		"show --no-pager -p Id,LoadState,SubState,MainPID,Triggers,FragmentPath,Environment,EnvironmentFiles -- *.service *.socket *.timer",
		"show --no-pager -p Id,ActiveState -- docker.service docker.socket",
	),
	"readlink": exactly("-f /var/run/docker.sock"),
	"docker": func(args []string) bool {
		return exactly("--host unix:///var/run/docker.sock ps -aq --no-trunc")(args) || len(args) > 2 && isContainerInspect(args[2:]) && args[1] == "unix:///var/run/docker.sock" && args[0] == "--host" ||
			isContainerRead(append([]string{"docker"}, args...))
	},
	// Asks the local daemon, which any user may do. The other subcommands of serve
	// publish ports.
	"tailscale": exactly("serve status --json"),
	// The status of each jail would list addresses of people.
	"fail2ban-client": exactly("status"),
	// Public keys. Other things to show are the private ones.
	"wg": exactly("show all peers"),
	// Terse: without the content of sets, which can be long lists of addresses.
	"nft":          exactly("-j -t list ruleset"),
	"firewall-cmd": exactly("--list-all-zones"),
	"podman": func(args []string) bool {
		return exactly("--remote=false ps -aq --no-trunc")(args) || len(args) > 1 && args[0] == "--remote=false" && isContainerInspect(args[1:]) || isContainerRead(append([]string{"podman"}, args...))
	},
	"sh": func(args []string) bool {
		return slices.Equal(args, []string{"-c", NamespaceSocketsScript}) || isContainerList(args)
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

// ContainerInspectFormat asks docker or podman for the fields boxray needs and no
// others: labels and environment variables hold secrets, and most never leave the
// machine. See keptLabels and addressVariables.
const ContainerInspectFormat = `{"id":{{json .ID}},"name":{{json .Name}},"image":{{json .Config.Image}},` +
	`"state":{{json .State.Status}},"pid":{{json .State.Pid}},"network_mode":{{json .HostConfig.NetworkMode}},` +
	`"project":{{json (index .Config.Labels "com.docker.compose.project")}},` +
	`"service":{{json (index .Config.Labels "com.docker.compose.service")}},` +
	`"health":` + health + `,"restarts":{{json .RestartCount}},"mounts":[null{{range .Mounts}},{"type":{{json .Type}},"name":{{json .Name}},"source":{{json .Source}}}{{end}}],` +
	`"ports":{{json .NetworkSettings.Ports}},"networks":{{json .NetworkSettings.Networks}},"labels":` + keptLabels + `,"env":` + addressVariables + `}`

// health prints the result of the health check, or "". It is taken out of the JSON
// of the state, as .State.Health is an error in old versions of Podman. That JSON
// also has the output of the checks, which stays on the machine; it cannot
// imitate what is looked for, as its quotes are escaped.
const health = `{{$h := split (json .State) "\"Health\":{\"Status\":\""}}` +
	`{{if gt (len $h) 1}}{{json (index (split (index $h 1) "\"") 0)}}{{else}}""{{end}}`

// addressVariables prints the environment variables that can hold an address: a
// URL, whose password the parser drops, or one named like DB_HOST or DB_PORT. The
// limits keep the output of many containers below MaxRead.
const addressVariables = `[""{{if .State.Pid}}{{range $i, $e := .Config.Env}}{{if lt $i 1000}}{{if lt (len $e) 2048}}` +
	`{{$last := ""}}{{range split (index (split $e "=") 0) "_"}}{{$last = upper .}}{{end}}` +
	`{{if or (gt (len (split $e "://")) 1) (eq $last "HOST" "HOSTNAME" "ADDR" "PORT" "PGHOST" "PGPORT" "DBHOST" "DBPORT")}},{{json $e}}{{end}}` +
	`{{end}}{{end}}{{end}}{{end}}]`

// keptLabels prints an object with the labels that say where Traefik routes
// what, and none of the others: some hold password hashes, headers or tokens.
// Kept are traefik.enable, traefik.docker.*, and of routers the rule and the
// service, of services the port. A URL only shows that it exists.
//
// Those that name what a platform such as Coolify deployed are kept too, by exact
// name.
//
// "_" is there for the commas. Nested ifs, because the "and" of old versions
// evaluates all its arguments, and index would fail.
const keptLabels = `{"_":""{{range $k, $v := .Config.Labels}}` +
	`{{if eq $k "coolify.managed" "coolify.type" "coolify.projectName" "coolify.environmentName" "coolify.resourceName" "com.docker.swarm.service.name" "com.docker.compose.project.working_dir" "com.dokku.app-name"}},{{json $k}}:{{json $v}}{{end}}` +
	`{{$p := split (lower $k) "."}}` +
	`{{if eq (index $p 0) "traefik"}}{{$keep := false}}{{if eq (len $p) 2}}{{$keep = eq (index $p 1) "enable"}}` +
	`{{else if eq (len $p) 3}}{{$keep = eq (index $p 1) "docker" "swarm"}}` +
	`{{else if eq (len $p) 5}}{{if eq (index $p 1) "http" "tcp"}}{{if eq (index $p 2) "routers"}}{{$keep = eq (index $p 4) "rule" "service"}}{{end}}{{end}}` +
	`{{else if eq (len $p) 7}}{{if eq (index $p 1) "http" "tcp"}}{{if eq (index $p 4) "loadbalancer"}}{{if eq (index $p 5) "server"}}{{if eq (index $p 6) "url"}},{{json $k}}:""{{end}}{{$keep = eq (index $p 6) "port"}}{{end}}{{end}}{{end}}{{end}}` +
	`{{if $keep}},{{json $k}}:{{json $v}}{{end}}{{end}}{{end}}}`

// containerCopy is the start of the command that copies a file out of a container.
// podman follows links without an option for it.
var containerCopy = map[string][]string{
	"docker": {"docker", "--host", "unix:///var/run/docker.sock", "cp", "-L"},
	"podman": {"podman", "--remote=false", "cp"},
}

// ContainerListScript prints the names in the archive of a directory of a
// container. A script, because the archive also holds the contents of files, which
// can be private keys: they must not leave the machine. The exit code 4 means
// that tar is not installed.
func ContainerListScript(runtime string) string {
	return `command -v tar >/dev/null || exit 4
command -v timeout >/dev/null && limit="timeout 30"
$limit ` + strings.Join(containerCopy[runtime], " ") + ` "$1" - | tar -tf -`
}

// isContainerRead allows copying out of a container only: the final "-", as the
// destination, is standard output.
func isContainerRead(argv []string) bool {
	copyOut, n := containerCopy[argv[0]], len(argv)
	return copyOut != nil && n == len(copyOut)+2 && slices.Equal(argv[:n-2], copyOut) &&
		isContainerPath(argv[n-2]) && argv[n-1] == "-"
}

func isContainerList(args []string) bool {
	return len(args) == 4 && args[0] == "-c" && args[2] == "sh" && isContainerPath(args[3]) &&
		(args[1] == ContainerListScript("docker") || args[1] == ContainerListScript("podman"))
}

func isContainerPath(s string) bool {
	id, name, ok := strings.Cut(s, ":")
	return ok && containerID.MatchString(id) && strings.HasPrefix(name, "/")
}

var containerID = regexp.MustCompile(`^[0-9a-f]{64}$`)

func isContainerInspect(args []string) bool {
	want := []string{"inspect", "--type", "container", "--format", ContainerInspectFormat, "--"}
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
