# Security

boxray may run as root and reads files full of credentials. Its output will be shared, committed and pasted into chats. Both facts drive these rules.

## Read-only on the target

- No writes, reloads, restarts, package installs or temporary files on the target. One exception: in a local scan, the file the user asked for with `-o` or `--save`, and its temporary sibling.
- No command that starts a stopped service, even indirectly: a client that connects to a socket held by systemd does.
- `podman` has no daemon: each command takes locks, and may update the time of `storage.lock`. This is accepted, but only once Podman already ran since the machine started. Otherwise it would create its storage.
- No `docker exec`, and no command that starts, stops or alters a container.
- HTTP requests to admin APIs are `GET` only. Caddy's admin API can reconfigure the server.
- No connection to databases, even without credentials.
- Only commands listed in `internal/host/policy.go` may run.

## Secrets

Secrets are dropped where they are read, not filtered at the end. Fact types have no field that could hold one, except `Container.Labels`, which the `docker` and `podman` collectors fill from an allowlist. Keep it that way.

| Source | Keep | Drop |
|---|---|---|
| Environment variables | Host, port and protocol parsed from URLs and from variables such as `DB_HOST` and `DB_PORT`, and the variable name | Every value |
| Command lines | Program name | Arguments |
| Proxy config | Domains, paths, upstream addresses | Auth blocks, headers, TLS keys, tokens |
| Labels | Compose project and service, Traefik labels for the rule, service, port and network, of Coolify `managed`, `type`, `projectName`, `environmentName` and `resourceName`, and those that name a Dokku application, a Swarm service and the directory of a Compose project | Everything else, including Traefik `basicauth`, and values of matchers such as `Header` |
| Health checks of containers | The status | The output of the checks |
| Mounts of containers | Names of volumes, paths of the machine | Options |
| Firewall rules | Action, protocol, ports, addresses, interface | Comments, names of application profiles, rules that are not understood |
| URLs | Scheme, host, port | User info, query, fragment |

- Variables of containers are filtered on the target: only URLs and names ending in `HOST`, `HOSTNAME`, `ADDR` or `PORT` reach boxray, passwords in URLs included. For units, `systemctl` cannot filter: the whole environment does. Both are dropped in memory, like the content of a proxy configuration. A password written where a host belongs, as in `redis://hunter2`, cannot be told from one.
- `Container.Labels` exists so that service collectors can read routing labels. The report writer must not serialise it.
- The runner never copies the text of a collector's error or panic into a diagnostic: it reports a fixed message and a code.
- Parser errors often quote the offending line. Never pass one through to a diagnostic: report the file and line number.
- The addresses in firewall rules are part of the result: they can show where administrators connect from.
- `tailscale serve status` is the only subcommand allowed: the others publish ports, or list people.
- `nft` and `firewall-cmd` can change rules: only `nft -j -t list ruleset` and `firewall-cmd --list-all-zones` are allowed, and only when a unit of that firewall is active. Comments and log prefixes of rules are dropped.
- `fail2ban-client status` and `wg show all peers` are the only forms allowed: the others list addresses of people, or private keys. Of the keys of peers, only the number is kept.
- Names of files are enough for the collections of CrowdSec, the guests of libvirt and the applications of PM2: `dump.pm2` has the whole environment of each. Of the SSH server and file shares, only settings and names are kept, not who may use them.
- What a user writes is limited in size and number, and never replaces what root runs: a port that a rootless container claims counts only if a process of that user listens on it, and a certificate of a user only if root has none for the domain.
- `--verbose` logs commands, never their output.

## Untrusted input

A container name, label, unit description or config file may be written by an attacker hoping to be scanned by an administrator.

- Pass arguments as argv. Values taken from the target are never put into a shell string, and the SSH quoting function is the only place that builds one.
- Put `--` before values taken from the target when the program supports it, and reject names that begin with `-` otherwise.
- `ReadFile` resolves links and refuses `/proc`, `/sys` and `/dev`: a path may come from a config file, or be a link made by its owner. Some files there look regular, but reading them blocks or consumes data (`/proc/kmsg`).
- Limit sizes: files read, command output, tar entries from `docker cp`, include depth. Detect include cycles.
- Limit what a parser produces, not only what it reads: nested blocks that inherit lists grow with the square of the input.
- When asking an API for data, connect to the address on which the expected process listens. `localhost` can be a stranger on `[::1]`.
- Archives are read in memory and never extracted, and the names of their entries are ignored.
- Strip control characters before printing target-supplied text to a terminal.

- What a user writes about their own containers can be a lie. The name of the user goes before each identifier, so that nothing is mistaken for a container of root, and a PID is only believed if its parent process belongs to that user: see `fact.MainPIDs`.

## Privileges

- Elevation is opt-in and applied per command, only where `Privileged` is set.
- Access to the Docker socket is equivalent to root on the machine. Do not advise adding a user to the `docker` group as if it were harmless.
- A scan without privileges must still succeed and say what is missing.

## Saved machines

- Directories are `0700` and files `0600`: they describe whole machines.
- `machine.json` holds an address and whether to use `sudo`. Never a password, a key or a path to one: these stay with `ssh` and `sudo`.
- Names are checked against a strict pattern before they become a path, and scans are named by a time that is parsed.
- boxray refuses to write or delete in a directory of another user. As root, this goes for the whole path, and it follows no link there: `sudo` that keeps the `HOME` of a user is refused. Use `-o`, or an `XDG_DATA_HOME` that belongs to root.

## The viewer

`boxray ui` shows descriptions of whole machines, with text that others chose, such as container names. It can also scan, with the SSH access of the user.

- It listens on `127.0.0.1` only. Other users of the machine can reach that port, so the page is under a random token, and everything else answers 404. The command that opens a browser is visible in the process list, so it gets another address, which leads to the page once, within 30 seconds, and no more once the page was shown. If someone else is faster, the page does not open: stop boxray.
- It refuses a `Host` other than `127.0.0.1` or `localhost`, so that a website cannot make its own domain lead there.
- The `Content-Security-Policy` only allows the script and style of the page, by hash, and requests to boxray itself. Never add `unsafe-inline`, `unsafe-eval` or another origin.
- In `frontend/`, never use `v-html`, nor a value of the scan as an address without checking it.
- Requests that change something are refused when they come from another website (`http.CrossOriginProtection`), and those with a body must be `application/json`. This holds even if the token leaks. Nothing changes on a `GET`.
- The page can start one thing: `boxray scan --save`, with a name, a destination and whether to use `sudo`. The program and its flags are fixed, arguments are never a shell string, and a destination that starts with `-` or has a space is refused.
- The page never asks for a password, and boxray never gets one from it. The process has no terminal, and `SSH_ASKPASS_REQUIRE=never`. Host key checking stays that of `ssh`: a server that is not known yet must be accepted in a terminal.
- A machine that was only imported has no address. Scanning it without one is an error, and never means "this machine".
