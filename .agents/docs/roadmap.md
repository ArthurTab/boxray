# V1 scope and build order

V1 ships everything below. The order exists so that each step can be checked on a real machine before the next one builds on it. Do not start a step while the previous one's check fails.

## 1. Skeleton

`cli`, `host` (local), `fact`, `collector` with its runner, `report`, the fake host, CI.

**Check:** `boxray scan -o out.json` writes a valid file with an empty graph.

## 2. SSH

The SSH `Host`, quoting, multiplexing, elevation, and the shared contract tests.

It comes early because it constrains how collectors read data. Added late, it forces rewriting them.

**Check:** the contract suite passes against both transports.

## 3. Base collectors

`process`, `socket`, `systemd`, `docker`.

**Check:** every listening port of a real machine is attributed to a process, unit or container with `--sudo`.

## 4. Correlation and Caddy

`graph`, the `Instances` helper and `ContainerFS`, then `caddy` as the first service collector. This proves the whole chain, from a domain to a Compose project.

**Check:** the reference case in [correlation](correlation.md) works with Caddy on the host and Caddy in a container.

Freeze the `Collector` and `Host` interfaces here. Later steps should only add packages.

## 5. Remaining collectors

Independent of each other, and good first contributions: `nginx`, `traefik`, `apache`, `haproxy`, `podman`, `cron`, `datastore`.

**Check:** the test list in [testing](testing.md) for each.

## 6. Declared dependencies and sampling

`Dependency` facts from container and unit environments, and `--sample`.

**Check:** an application configured with `DATABASE_URL` is linked to its database, and the secret scan finds nothing.

## 7. Viewer

`boxray ui`: one diagram of a result, with each project in its frame.

**Check:** the result of a real machine shows each site with its way to its database, without any request to another machine.

## Saved machines

Added after step 7: `scan --save`, `boxray machines`, and the list of machines in `boxray ui`, which can scan them again.

**Check:** a machine added in the page shows its diagram, and scanning it again adds to its history.

## Problems and changes

Added after the first release: collectors describe what can be wrong with their technology, and two scans of a machine can be compared, with `boxray diff` and in the page.

**Check:** a port that is opened to everyone between two scans shows as a change and, for a database, as a new problem.

## 8. Release

End-to-end tests, JSON Schema published, binaries for Linux and macOS on amd64 and arm64, README with a sample result.

## Not in V1

- Scanning a network, or several machines in one run or one diagram
- A daemon or a scheduler
- Accounts, or a server that several people use
- Kubernetes
- External plugin executables
- Windows
