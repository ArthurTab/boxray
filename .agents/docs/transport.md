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
	// Dial opens a TCP connection as if made from the target. Over SSH, a
	// refused connection may only show as an error of the first Read.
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

Errors wrap `fs.ErrNotExist` and `fs.ErrPermission` where they apply, in both implementations. Collectors rely on `errors.Is`. A command that runs and exits non-zero is an `Output`, not an error. A command that is not installed wraps `fs.ErrNotExist`, and one that is not executable `fs.ErrPermission`. Exit code 255 is an error too, because `ssh` uses it when the connection is lost. Paths are absolute.

`host.MatchGlob` gives every implementation the same `Glob` rules: a leading wildcard skips dotfiles, as in a shell; no match is an empty list; a missing or unreadable directory is an error.

A file, or one output stream of a command, is limited to 16 MiB (`host.MaxRead`). Going over is an error, never a truncation. `ReadFile` reads regular files only, and refuses a path that leads to `/proc`, `/sys` or `/dev`, through a link or not. A local read without elevation checks the file it opened. Over SSH or with `--sudo`, a shell script checks then reads: whoever owns the path can swap the file in between, so the read is limited to 30 seconds. What is read is only ever parsed, never shown.

## Local

- Linux only. On macOS and Windows, `boxray scan` without `--host` stops with a message pointing to `--host`.
- Files are read directly, commands run through `os/exec` with a minimal environment: an inherited `DOCKER_HOST` would describe another machine.

## SSH

- Uses the system `ssh` binary, not a Go SSH library. The user's `~/.ssh/config`, aliases, keys, agent, jump hosts and `known_hosts` then work unchanged: if `ssh pi` works, `--host pi` works.
- One multiplexed connection (`ControlMaster`) is opened for the whole scan and closed at the end, including on interrupt. The control socket lives in a private temporary directory.
- Host key checking is never relaxed.
- `ssh` joins its arguments into a string for the remote shell. The SSH implementation must therefore quote every argument for POSIX `sh`. This happens in one function, tested with spaces, quotes, `$`, backticks and newlines.
- A `--host` value beginning with `-` is rejected, otherwise it would be read as an `ssh` option.
- That string contains no shell syntax, only quoted words starting with `env`: the login shell may be `fish`. Backslashes are escaped outside the quotes for the same reason.
- Files are read with `head` and directories listed with `ls`. Errors are recognised by their text, which is stable because the locale is always C.
- At most 8 commands run at once. `sshd` refuses more than 10 sessions per connection by default.
- Options that would disturb a scan (`RemoteCommand`, terminal, forwardings, agent) are overridden. Commands use `BatchMode`: only the initial connection can prompt.
- `Dial` uses `ssh -W`. If the server forbids forwarding, reading from the connection returns an error and the collector falls back to files.
- The client can be Linux or macOS. The target is always Linux.

## Round trips

A process list read file by file from `/proc` is thousands of SSH commands. Rules:

- Ask for everything in one command: one `ps`, one `ss`, one `systemctl show` for all units, one `docker inspect` for all containers.
- Never call `Run` or `ReadFile` in a loop over processes.
- Looping over proxy config files and environment files is fine: there are few of them.

## Privileges

- By default nothing is elevated.
- `--sudo` runs commands marked `Privileged` through `sudo -n`, which fails rather than prompting.
- Elevation is tested once, with `sudo true`, before any collector runs. If it does not work, the scan stops: the user asked for it. A sudoers file that only allows some programs must therefore allow `true`.
- `--ask-sudo-password` prompts on the local terminal and sends the password on the standard input of `sudo -S`. It is never an argument, never logged and never stored. `sudo -k` ignores cached credentials, so that sudo consumes the password instead of leaving it to the command. A sudoers file with `NOPASSWD` for some commands only defeats this, so an entry in `policy.go` must never read standard input. There is no prompt when sudo needs no password. Commands run by boxray never read standard input.
- `ReadFile` and `Glob` first try as the normal user, and retry elevated only after a permission error.
- Already running as root counts as elevated; `sudo` is not called.

## Container files

`ContainerFS` uses `docker cp -L <container>:<path> -`, which streams a tar archive. It works on images with no shell and runs nothing in the container. `docker exec` is not allowed. For Podman, it is `podman cp`.

`Glob` lists the names in such an archive with `tar -t`, on the target: the archive also holds the contents, which can be private keys. Without `tar` it returns `errors.ErrUnsupported`.

Other runtimes than `docker` and `podman` return `errors.ErrUnsupported`.

## Command policy

`internal/host/policy.go` lists every program and subcommand boxray may run. `Run` rejects anything else, in both modes. The few commands the transport needs for itself are constants in the same file. Adding an entry is a security-relevant change and goes through the `security-reviewer` agent.
