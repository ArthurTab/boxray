# AGENTS.md

boxray: a Go CLI that scans one Linux machine, discovers what runs on it (services, containers, ports, reverse-proxy routes, jobs) and how it is connected, and writes the result as a JSON graph. It can also show that result in the browser.

```bash
boxray scan -o /path/result.json               # run on the target machine
boxray scan --host user@pi -o /path/result.json # run from your own machine, over SSH
boxray ui /path/result.json                     # look at it in the browser
```

Status: steps 1 to 7 of the roadmap are built: skeleton, SSH, correlation, all V1 collectors, declared dependencies, sampling and the viewer. `.agents/docs/` is the contract the code must follow. If a package named there does not exist yet, create it as described; do not invent a different layout.

## Commands

```bash
go build ./cmd/boxray
go test ./...
go test ./internal/collectors/proxy/caddy -run TestCollect
go test -race ./...
golangci-lint run
cd frontend && pnpm lint && pnpm typecheck && pnpm test:unit && pnpm build # after a change there; commit dist too
cd website && pnpm typecheck && pnpm build # after a change there, or in docs/images
```

## Always

- boxray is read-only on the target. Never write, restart, reload, install or `exec` into a container. See [Security](.agents/docs/security.md).
- Collectors reach the target only through `host.Host`. No `os.ReadFile`, `os/exec`, `net.Dial` or `net/http` default client in `internal/collectors/`: it would silently read the wrong machine during an SSH scan.
- Never put a secret, a raw environment value or a full command line in a fact, a diagnostic, a log or a fixture.
- Collectors emit facts and know nothing about each other. Linking facts together belongs in `internal/graph`.
- A collector that fails must not fail the scan. It returns the facts it has, plus diagnostics.
- The JSON output is a public API. Follow the `change-json-schema` skill for any change to it.
- stdout carries JSON only. Progress and logs go to stderr.
- Commit each small step as soon as it works, without waiting to be asked, as a Conventional Commit. Push only when the maintainer asks. See [Git](.agents/docs/code-style.md#git).

## Skills

Load the skill before starting work in these areas:

- `add-collector`: supporting a new technology, or extending an existing collector
- `change-json-schema`: any change to the output format
- `capture-fixture`: recording real machine output for tests
- `release`: tagging and publishing a version

## Agents

- `architect`: design questions, new abstractions, changes that touch several packages. Use before writing the code.
- `collector-reviewer`: after a collector is added or changed.
- `security-reviewer`: after changes to `internal/host`, commands run on the target, privilege handling, or anything that parses configuration containing secrets.

## Details

- [Architecture](.agents/docs/architecture.md)
- [Collectors](.agents/docs/collectors.md)
- [Local and SSH transport](.agents/docs/transport.md)
- [Correlation](.agents/docs/correlation.md)
- [JSON output](.agents/docs/json-output.md)
- [CLI](.agents/docs/cli.md)
- [Frontend](.agents/docs/frontend.md)
- [Security](.agents/docs/security.md)
- [Testing](.agents/docs/testing.md)
- [Code style and git](.agents/docs/code-style.md)
- [V1 scope and build order](.agents/docs/roadmap.md)
