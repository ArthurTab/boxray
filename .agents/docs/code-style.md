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

Work in small steps, and commit each one before starting the next:

1. Make one change that is useful alone: a collector, a fix, a text. Its tests, documentation, `want.json` and `frontend/dist` belong to it.
2. Run the checks for what it touches. A commit never leaves the build or the tests broken.
3. Read `git status` and `git diff`, and stage only the files of this step.
4. Commit, without waiting to be asked.

Two subjects are two commits: if the message needs an "and", split it. A fix found in review is a commit of its own, and so is a move or a rename without any change of behaviour.

Messages are Conventional Commits, in English, with the package as scope:

```
fix(caddy): ignore addresses that visitors can forge

Why, when the title does not say it.
```

- Types: `feat`, `fix`, `refactor`, `docs`, `test`, `ci`, `chore`. `!` after the scope for a breaking change.
- The title says what changes for the reader, in the imperative, without a final period.

Pushing is different, as others see it: only when the maintainer asks, and after all the checks of `AGENTS.md`. Then look at the CI until it is green. Never rewrite what is already pushed.

- The maintainer works on `main`. Other contributors use `feat/<topic>` or `fix/<topic>`, with one collector per pull request.
- Changing behaviour described in `.agents/docs/` means changing the document in the same commit.

For the page, see [the frontend](frontend.md#style).
