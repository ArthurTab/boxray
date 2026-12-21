# Local and SSH transport

`host.Host` is the only door to the machine being scanned. The same collector code runs in both modes and cannot tell which one is active.

```go
package host

import (
	"context"
	"net"
)

type FS interface {
	ReadFile(ctx context.Context, path string) ([]byte, error)
	// Glob supports wildcards in the last path element only. See MatchGlob.
	Glob(ctx context.Context, pattern string) ([]string, error)
}

type Host interface {
	FS
	Info() Info
	Run(ctx context.Context, cmd Command) (Output, error)
	// Dial opens a TCP connection as if made from the target.
	Dial(ctx context.Context, address string) (net.Conn, error)
	// ContainerFS reads files inside a container without running anything in it.
	ContainerFS(runtime, id string) FS
}

type Info struct {
	Name      string
	OS        string // contents of ID in /etc/os-release
	Kernel    string
	Arch      string
	Transport string // "local" or "ssh"
	Elevated  bool   // privileged commands are available
}

type Command struct {
	Args       []string // argv; never a shell string
	Privileged bool     // use elevation if the user enabled it
}

type Output struct {
	Stdout   []byte
	Stderr   []byte
	ExitCode int
}
```

Errors wrap `fs.ErrNotExist` and `fs.ErrPermission` where they apply, in both implementations. Collectors rely on `errors.Is`. A command that runs and exits non-zero is an `Output`, not an error. A command that is not installed wraps `fs.ErrNotExist`.

`host.MatchGlob` gives every implementation the same `Glob` rules: a leading wildcard skips dotfiles, as in a shell; no match is an empty list; a missing or unreadable directory is an error.

A file, or one output stream of a command, is limited to 16 MiB (`host.MaxRead`). Going over is an error, never a truncation. `ReadFile` reads regular files only.

## Local

- Linux only. On macOS and Windows, `boxray scan` without `--host` stops with a message pointing to `--host`.
- Files are read directly, commands run through `os/exec`.

## SSH

- Uses the system `ssh` binary, not a Go SSH library. The user's `~/.ssh/config`, aliases, keys, agent, jump hosts and `known_hosts` then work unchanged: if `ssh pi` works, `--host pi` works.
- One multiplexed connection (`ControlMaster`) is opened for the whole scan and closed at the end, including on interrupt. The control socket lives in a private temporary directory.
- Host key checking is never relaxed.
- `ssh` joins its arguments into a string for the remote shell. The SSH implementation must therefore quote every argument for POSIX `sh`. This happens in one function, tested with spaces, quotes, `$`, backticks and newlines.
- A `--host` value beginning with `-` is rejected, otherwise it would be read as an `ssh` option.
- `Dial` uses `ssh -W`. If the server forbids forwarding, it returns an error and the collector falls back to files.
- The client can be Linux or macOS. The target is always Linux.

## Round trips

A process list read file by file from `/proc` is thousands of SSH commands. Rules:

- Ask for everything in one command: one `ps`, one `ss`, one `systemctl show` for all units, one `docker inspect` for all containers.
- Never call `Run` or `ReadFile` in a loop over processes.
- Looping over proxy config files is fine: there are few of them.

## Privileges

- By default nothing is elevated.
- `--sudo` runs commands marked `Privileged` through `sudo -n`, which fails rather than prompting.
- `--ask-sudo-password` prompts on the local terminal and sends the password on the standard input of `sudo -S`. It is never an argument, never logged and never stored. Commands run by boxray never read standard input.
- `ReadFile` first tries as the normal user, and retries elevated only after a permission error.
- Already running as root counts as elevated; `sudo` is not called.

## Container files

`ContainerFS` uses `docker cp -L <container>:<path> -`, which streams a tar archive. It works on images with no shell and runs nothing in the container. `docker exec` is not allowed.

It is built in step 4 of the [roadmap](roadmap.md). Until then its methods return `errors.ErrUnsupported`.

## Command policy

`internal/host/policy.go` lists every program and subcommand boxray may run. `Run` rejects anything else, in both modes. Adding an entry is a security-relevant change and goes through the `security-reviewer` agent.
