# Architecture

## Pipeline

```
        host.Host (local | ssh)
                 |
   base collectors (parallel)      process, socket, systemd, docker, podman
                 |  facts
   service collectors (parallel)   caddy, nginx, traefik, apache, haproxy, cron, datastore,
                 |                  cloudflared, tailscale, coolify, ufw
                 |  facts
        graph builder (correlation)
                 |  nodes + edges
        checks of the collectors
                 |  problems
          report writer (JSON)
```

1. The CLI opens a `Host`: the current machine, or a remote one over SSH.
2. Base collectors describe the machine: what runs, what listens, what is containerised.
3. Service collectors look inside programs that base collectors found. They receive the base facts, so they can locate a Caddy running as a unit and another one running in a container.
4. The graph builder links facts into nodes and edges. This is the core of the product.
5. The checks that collectors describe look for problems in the whole graph. Only then is it pruned, so that what has a problem stays.
6. The report writer serialises the graph and the problems.

There are exactly two phases. Within a phase, collectors run concurrently and cannot see each other's facts. Do not add a dependency graph between collectors: if a collector seems to need one, the logic probably belongs in the graph builder.

## Packages

| Package | Role | May import |
|---|---|---|
| `cmd/boxray` | `main`, nothing else | `cli` |
| `internal/cli` | Flags, exit codes, wiring | everything below |
| `internal/ui` | HTTP server of `boxray ui`: the page, and the API that it uses | `frontend`, `store`, `diff`, `report` |
| `internal/store` | Saved machines and their scans, and files that are replaced in one step | standard library |
| `frontend` | The page, built and embedded | nothing |
| `website` | The public website: Astro, in English and French. Not part of the program, and the only folder that is published | nothing |
| `internal/diff` | What changed between two results, for `boxray diff` and the page | `report`, `check`, `graph` |
| `internal/host` | `Host` interface, local and SSH implementations, command policy | standard library |
| `internal/host/hosttest` | Fake `Host` backed by fixtures | `host` |
| `internal/fact` | Fact types | standard library |
| `internal/collector` | `Collector` interface, runner, and what any collector can need: `Instances`, `CgroupOwner`, `Users`, `Decode`, `Named`, `BackupName`, `DDNSName` | `host`, `fact` |
| `internal/collector/proxy` | What collectors of proxies and tunnels share: `Collect`, `Proxy` | `collector`, `host`, `fact` |
| `internal/collector/env` | `Dependencies`: the addresses in environment variables | `collector/proxy`, `fact` |
| `internal/collector/container` | `Inspect` and `Rootless`, for Docker and Podman | `collector`, `collector/env`, `host`, `fact` |
| `internal/collector/firewall` | What collectors of firewalls share: `Check`, `ParseIptables`, `Finish` | `collector`, `fact` |
| `internal/collector/collectortest` | Runs a collector against its fixtures | `collector`, `fact`, `hosttest` |
| `internal/collectors/<family>/<name>` | One package per technology | `collector` and its packages above, `check`, `host`, `fact` |
| `internal/collectors` | The registry: `All()` | every collector |
| `internal/graph` | Correlation, node identity, types of nodes and edges | `fact` |
| `internal/check` | `Check`: what can be wrong, described by collectors, and the search for it | `graph` |
| `internal/report` | JSON types and writer | `graph`, `check` |

The JSON types of nodes, edges and diagnostics belong to `graph`; `report` reuses them and defines the rest of the document. `cli` maps the host information and the collector runs into them, so `report` never imports `host` or `collector`.

Collectors are sorted in folders by family, which hold no code of their own:

| Family | What |
|---|---|
| `system` | What the machine runs: processes, sockets, units, jobs, virtual machines |
| `container` | Runtimes, and the platforms that manage containers |
| `proxy` | Web servers and proxies, with what runs behind them |
| `tunnel` | Sites that are reached without an open port |
| `vpn` | Private networks |
| `firewall` | Rules on ports |
| `security` | Logins, bans and certificates |
| `data` | Databases, backups and file shares |

A collector never imports another collector, `graph` or `report`. `graph` never imports `host`: correlation is a pure function of the facts, which keeps it testable without a machine.

## Design decisions

**Interfaces, not base classes.** Go has no abstract classes, and a "ReverseProxy" base type would not help: a Caddy can be a systemd unit, a containerised process and a proxy at once. Collectors share an output vocabulary (facts), not a parent.

**Collectors describe problems, and never look for them.** Whoever knows Caddy knows that its admin API must not be open, so that knowledge belongs in its package. Whether it *is* open takes the port, the program and the firewall, which come from other collectors. So a collector may implement `Checker` and return conditions, which run on the finished graph. It is a second interface and not a method of `Collector`, because some technologies have nothing to check. `check` has the types of the graph under its own names, so that collectors still never import `graph`.

**Plugins are compiled in.** Adding a collector means adding one package and one line in the registry. Go's `plugin` package requires the plugin and the binary to be built with the same toolchain and dependency versions, which is unworkable for contributors. External executables speaking JSON are possible later, because the fact types are plain data. Do not build that until someone needs it.

**Explicit registry, no `init()` side effects.** `All()` returns a literal slice. What is compiled in is readable in one place, and tests can build their own list.

**Agentless over SSH.** Nothing is copied to the target. The cost is that every remote operation is a round trip, so collectors ask for data in bulk. See [transport](transport.md).

**Facts carry no rendering.** No labels, colours or positions, and collectors have no user interface: one thing on screen, such as a container, often comes from several of them. The page of `boxray ui` only reads the public JSON, like any other program would. It shows a kind, link or attribute that it does not know as it is, so a new collector needs no change in `frontend/`.

**One diagram, not a set of views.** It shows what is linked and groups what belongs together. What is left out, such as system jobs, is listed in a panel. See [the frontend](frontend.md).

**The page is one file, and it is committed.** `frontend/` builds `frontend/dist/index.html`, with its script, style and font inside, and `frontend/embed.go` embeds it. `go build` and `go install` therefore never need Node, and the same file works when it is opened from a disk or put on any web server. CI builds it again and fails if it differs.

**Partial results are normal.** Missing permissions and unreadable files are expected. They appear in the output as diagnostics so that a reader can tell "nothing there" from "could not look".

**Two parsers from outside.** `go.yaml.in/yaml/v3` and `github.com/BurntSushi/toml` read the files of Traefik, Envoy and frp. Both are pure Go without dependencies, and writing them again would be thousands of lines. Only `collector.Decode` may call them: it limits what a hostile file can do, and never returns their errors, which quote the file.

**Saved scans are plain files.** One directory for each machine and one file for each scan, in the public format. No database: the list is short, files are easy to copy or delete, and any tool can read them.

**The page scans through the command.** `boxray ui` starts `boxray scan --save` as a child process instead of calling the scan code. There is one way to scan, a crash or a stuck connection stays out of the server, and stopping is a signal, as with Ctrl-C.

**The API of the page is private.** Only the page of the same binary uses `/api/v1/`, so it can change at any time. The public format is that of the results.

## When to revisit

Raise it with the `architect` agent before:

- adding a method to `Host` or `Collector` (every implementation and every contributor pays for it)
- adding a fact type
- adding a third phase
- adding a runtime dependency
