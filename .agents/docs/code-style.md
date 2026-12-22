# Code style and git

## Go

- `gofmt`, `go vet` and `golangci-lint run` pass with no new exclusions.
- Prefer the standard library. A dependency needs a reason in the pull request: what it replaces and how much code that would be. The binary stays static (`CGO_ENABLED=0`).
- Accept interfaces, return structs. Define an interface when a second implementation exists or a test needs one.
- `context.Context` is the first parameter of anything that reaches the target.
- Wrap errors with what was being attempted: `fmt.Errorf("read caddy autosave: %w", err)`. Compare with `errors.Is` and `errors.As`, never by text.
- No global mutable state, no `init()` registration, no `panic` for expected conditions.
- No package called `utils`, `common` or `helpers`.
- Comments explain why. Record the quirk that forced the code: "Podman reports an empty list as null".

## Parsing

- Prefer machine-readable output: `--format json`, `systemctl show`, `ss -H`, `ps -o field=`.
- Force a stable locale (`LC_ALL=C`) in the transport, not in each collector.
- Keep parsing separate from reading: `parse(data []byte) (config, error)` is tested without a host.

## Git

- Branches: `feat/<topic>`, `fix/<topic>`.
- Conventional Commits, with the package as scope: `feat(caddy): read routes from autosave.json`.
- One collector per pull request.
- Changing behaviour described in `.agents/docs/` means changing the document in the same pull request.

## JavaScript

Only in `web/`, with bun and a committed `bun.lock`. Everything there is a development dependency: what is built must work alone. Prefer the browser to a library, and pure functions in `scan.ts` and `diagram.ts` to code in components.
