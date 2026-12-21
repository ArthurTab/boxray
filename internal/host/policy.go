package host

import "fmt"

// policy maps each program boxray may run to a check of its arguments. The
// check is a function because a subcommand prefix is not enough: `ss -K` closes
// sockets, and `docker cp` can write into a container.
//
// It is empty until the first collector needs a command. Adding an entry is a
// security-relevant change: see .agents/docs/security.md.
var policy = map[string]func(args []string) bool{}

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
