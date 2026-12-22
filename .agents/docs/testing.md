# Testing

`go test ./...` needs no Docker, no root, no network and no Linux. It must pass on a contributor's Mac.

## Collectors: fixtures

Each collector is tested against recorded output through the fake host in `internal/host/hosttest`.

```
internal/collectors/proxy/caddy/testdata/
  systemd-admin-api/
    host.json        what differs from the default host.Info, e.g. {"Elevated": true}
    known.json       base facts given to a service collector
    commands.json    argv -> stdout, stderr, exit code, or an error
    errors.json      path -> error, for files that are missing or unreadable
    http.json        address and path -> response
    root/            files on the machine
    containers/      files per container ID
    want.json        expected status, facts and diagnostics
```

- `collectortest.Run(t, New())` runs a collector against every directory of `testdata`, through the real runner.
- The fake host applies the command policy, so a missing entry in `policy.go` fails the test.
- The fake host fails the test on any command, file or address absent from the fixture. An unexpected read is a bug or a missing fixture.
- Expected errors are therefore declared, as `not_exist` or `permission`: in the `error` field of a command, or in `errors.json`, where a container path is written `<container id>:/path`.
- Symbolic links in a fixture are relative and stay inside it.
- `hosttest` knows only `host`. Helpers that need facts or collectors (`want.json`, the secret search) are in `internal/collector/collectortest`. `known.json` is a list such as `[{"Process": {"PID": 1}}]`. `http.json` is a list such as `[{"address": "localhost:2019", "path": "/x", "status": 200, "body": ""}]`, or `"error"` to refuse the connection; only `GET` is answered.
- `go test ./internal/collectors/proxy/caddy -update` rewrites `want.json`. Read the diff before committing it.
- Record fixtures with the `capture-fixture` skill. They must contain no real secret, domain or public IP.

Every collector covers at least:

1. absent
2. running on the host
3. running in a container, with `Vantage` set (service collectors)
4. permission denied
5. malformed input: a diagnostic, no panic
6. a planted secret that must not appear anywhere in the result

Use the marker `BOXRAY_TEST_SECRET` for case 6. The shared test helper searches every result for it.

## Correlation

Table tests on `internal/graph`: facts in, nodes and edges out. No host involved. Each rule in [correlation](correlation.md) has a test, and so does each ambiguous case. One test shuffles the facts and checks that the output is identical.

## Report

Golden files, validated against `schema/boxray.v1.schema.json`.

## Transport

- Run the same contract test suite against the local and SSH implementations: missing file, permission denied, non-zero exit, large output, cancelled context.
- The SSH side runs against a real `sshd`, started by the test as the current user on the loopback interface. It is skipped when `sshd` is not installed, except in CI.
- Fuzz the shell quoting function by round-tripping through `sh`.

## End to end

The check of roadmap step 3 is a test to run against a real machine:

```bash
BOXRAY_HOST=user@pi go test -tags e2e -run Attribution -v ./internal/collectors
```

It uses `sudo -n` on the target, only reads, and fails if a listening port has no known owner.

Behind the `e2e` build tag, on Linux in CI: start a small Compose stack behind Caddy, scan it locally and through a throwaway SSH server, and compare both results. They must match apart from `scan` and durations.

## Parsers

Every hand-written parser has a fuzz test. The property is: no panic, and it terminates.

## The page

- Unit tests are next to the code (`parseScan.test.ts`) and run with Vitest.
- `frontend/tests/e2e` runs the built `boxray ui` in Chromium, Firefox and WebKit, and fails on any error in the console, such as something that the content policy blocks.
- The end-to-end tests give boxray a temporary `XDG_DATA_HOME`, never the machines of whoever runs them. The one that scans needs Linux.
- Both use `frontend/tests/fixtures/scan.json`, which is made up. Never use a real scan.
