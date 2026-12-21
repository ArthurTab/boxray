package host

import "fmt"

// policy maps each program boxray may run to a check of its arguments. The
// check is a function because a subcommand prefix is not enough: `ss -K` closes
// sockets, and `docker cp` can write into a container.
//
// Allowed commands must never read standard input, whatever their arguments: the
// sudo password may still be there. See setUpSudo.
//
// It is empty until the first collector needs a command. Adding an entry is a
// security-relevant change: see .agents/docs/security.md.
var policy = map[string]func(args []string) bool{}

// The transport itself runs these, besides `true` to test sudo and `ls` to list
// a directory. They are constants: values are passed as arguments, never put
// into the script.
const (
	// probeScript prints one value per line, then the os-release file. It is the
	// first command sent, and must contain a newline: a csh login shell, where
	// quote is unsafe, fails on it before any value of the target is sent.
	probeScript = `uname -s; uname -n; uname -r; uname -m; id -u
cat /etc/os-release 2>/dev/null || cat /usr/lib/os-release 2>/dev/null || :`

	// readScript prints at most $2 bytes of the regular file $1.
	readScript = `if [ -e "$1" ] && [ ! -f "$1" ]; then exit 3; fi
exec head -c "$2" -- "$1"`
)

func checkPolicy(argv []string) error {
	if len(argv) == 0 {
		return fmt.Errorf("empty command: %w", ErrNotAllowed)
	}
	if allowed := policy[argv[0]]; allowed == nil || !allowed(argv[1:]) {
		// The program name only: arguments could hold a secret.
		return fmt.Errorf("run %s: %w", argv[0], ErrNotAllowed)
	}
	return nil
}
