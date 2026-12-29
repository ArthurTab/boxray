# CLI

```
boxray scan [flags]
boxray ui [flags] [result.json]
boxray diff <machine> | <old.json> <new.json>
boxray machines [remove <name>]
boxray collectors      list collectors, their phase and summary
boxray version
```

## `boxray scan`

| Flag | Effect |
|---|---|
| `-o, --output <path>` | Write the JSON to this path. Without it, or with `-`, write to stdout. |
| `--save <name>` | Keep the result under the name of a machine, instead of `-o`. See [saved machines](#saved-machines). |
| `--host <destination>` | Scan this machine over SSH. Accepts anything `ssh` accepts, including config aliases. Without it, scan the current machine. |
| `--sudo` | Run privileged commands through `sudo -n`. |
| `--ask-sudo-password` | As `--sudo`, prompting for the password. |
| `--sample <duration>` | Watch connections for this long, e.g. `30s`. Default: one snapshot. |
| `--only <names>` | Run these service collectors only. Base collectors always run. |
| `--skip <names>` | Skip these collectors, separated by commas. They appear in the output as `skipped`. |
| `--all` | Keep nodes that are normally pruned. |
| `--timeout <duration>` | Limit for the whole scan, excluding `--sample`. Default: none, but each collector has 60 seconds. |
| `--strict` | Exit with code 3 if any collector was partial or failed. |
| `-v, --verbose` | Log each command run on the target to stderr. |

An unknown collector name is a usage error that lists the valid names.

A flag is added in the roadmap step that implements it. Until then it is a usage error: never accept a flag and ignore it.

## Output file

The file is always written **on the machine where boxray runs**, including with `--host`.

- Write to a temporary file in the same directory, then rename. An interrupted scan never leaves half a file or destroys the previous result.
- Create it with mode `0600`: the result describes the whole machine.
- An existing file is replaced. Anything else at that path (directory, device, symbolic link) is an error. A missing parent directory is an error; do not create it.
- As root, write to a directory that only root can modify. In a directory shared without the sticky bit, another user can replace the result.
- Check that the destination is writable before scanning, not after.

## Saved machines

`-o` exports a result to a file that belongs to the user. `--save` keeps it in a directory that boxray manages:

```
$XDG_DATA_HOME/boxray/           ~/.local/share/boxray/ by default, on Linux and macOS
  pi/
    machine.json                 {"host": "user@pi", "sudo": true}
    2026-12-22T09-30-00Z.json    one for each scan, by when it started, in UTC
```

- The first scan needs `--host`, or saves the current machine. Later ones only need `--save pi`: the address and `--sudo` are remembered. `--sudo=false` changes the latter.
- A name never changes machine: another `--host` is an error, so that a history is about one machine.
- A machine is saved with its first complete scan. A scan that fails leaves nothing.
- Names have lowercase letters, digits, `.`, `-` and `_`.
- `boxray machines` lists them on stdout. `boxray machines remove <name>` deletes one and its scans, without asking.
- Scans are never deleted on their own.

## `boxray diff`

Tells what changed between the last two scans of a [saved machine](#saved-machines), or between two results, the older first.

```
! container db is a database that listens on every address, and no known firewall rule stops other machines.
    Make it listen on 127.0.0.1, or publish its port there if it is in a container. [...]
+ container immich
- domain old.example.com
~ container db: port 5432/tcp: local -> open
~ container web: image: web:1 -> web:2
= solved: unit bot.service has failed.
```

- The changes go to stdout, and nothing when there are none. All the rest goes to stderr, so a job can send stdout by mail or to a chat only when there is something: `changes=$(boxray diff pi)`. It is text for people: compare the results themselves in a program.
- The exit code is 0 whether something changed or not, and 1 when there are not two scans to compare.
- **Left out**, as it changes by itself: open connections and what is only there because of one, except units written for the machine, sessions of users, temporary ports, renewed certificates, restarts, and the state of what a timer starts, unless it failed.
- **Ports** are summed up as `local`, `limited` (a VPN or some addresses) or `open`.
- stderr warns when a difference may come from the scans: other rights, another version of boxray, a collector that failed in one of them, `--all`, or two machines.

## `boxray ui`

Shows the [saved machines](#saved-machines) in the browser, and scans them. With a file, shows that result first, without saving it.

| Flag | Effect |
|---|---|
| `--no-open` | Only print the address. |
| `--port <n>` | Listen on this port of `127.0.0.1` instead of a free one. |

- "Scan" runs `boxray scan --save` as a separate process, so that both ways do the same. It has no terminal: when `ssh` or `sudo` would ask something, such as a password or whether to trust a new server, the scan fails and the page gives the command to run in a terminal.
- It runs until Ctrl-C, which stops the scans that the page started and exits with 0.
- As root it opens no browser, and failing to open one is not an error: the address is printed on stderr.
- On a machine without a screen, forward the port: `ssh -L 8080:127.0.0.1:8080 server boxray ui --no-open --port 8080 result.json`.

## Exit codes

| Code | Meaning |
|---|---|
| 0 | Result written. It may be partial: see `diagnostics`. |
| 1 | No result: connection failed, output not writable, timeout. |
| 2 | Usage error. |
| 3 | Result written, but incomplete, with `--strict`. |

## Messages

On stderr, end with a one-line summary: nodes, edges, problems other than `info`, warnings, and the output path. If permissions hid something, say that `--sudo` would give a fuller result. Colours only when stderr is a terminal and `NO_COLOR` is unset.
