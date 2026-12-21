# Correlation

`internal/graph` turns facts into nodes and edges. Facts from different collectors use different identifiers for the same thing, and this package reconciles them. It is pure: same facts in, same graph out, whatever their order.

## The case that must work

```
app.example.com
  -> caddy.service                 Route.Hosts
  -> localhost:3000                Route.Upstreams, vantage: host
  -> docker-proxy listens on 3000  Listener
  -> container myapp-web-1         Container.Ports 3000 -> 8080
  -> Compose project myapp         Container.Project
```

The output must link Caddy to the container directly. `docker-proxy` is plumbing and does not appear.

## Steps

1. **Index** containers by ID, name, IP and network alias; units by name; processes by PID; listeners by vantage, address and port.
2. **Assign owners.** A process belongs to its container if it has one, else to its unit, else it stands alone. Login sessions and user slices are not services. Believe a container ID only if a runtime collector reported that container: users can name their own cgroups.
3. **Create nodes** for containers, Compose projects, units, standalone processes that listen, domains, jobs, and external endpoints.
4. **Resolve endpoints** (next section) for routes, dependencies and connections.
5. **Create edges**, merging duplicates and keeping the evidence of each.
6. **Prune** units and standalone processes with no listener and no edge, such as stock system units. Containers are always kept. Pruned items are counted in the output, and `--all` keeps them.

## Resolving an endpoint

Given host, port and vantage, try in order:

1. **Vantage is a container and host is loopback:** the container itself.
2. **Vantage is a container and host is a name:** aliases, names and service names on the networks that container is attached to. Never match across networks it does not share.
3. **Host is a container IP:** that container. Network IPs can repeat across networks, so check the network when the vantage has one.
4. **Host is loopback or one of the machine's addresses, vantage is the host:** a published container port first, then a listener on that port. This order is what removes `docker-proxy`.
5. **Host is a Docker gateway or `host.docker.internal`:** as step 4.
6. **Otherwise:** an external node, keyed by host and port.

Match wildcard listeners (`0.0.0.0`, `::`, `*`) after exact addresses. Treat IPv4-mapped IPv6 as IPv4.

If two candidates remain, create no edge and add an `ambiguous_endpoint` diagnostic listing them. A missing edge with an explanation is better than a wrong one.

## Direction of connections

A connection is seen from both ends. The end whose local port has a listener is the server; the edge goes from the client to it. Drop connections from a process to itself, and the SSH session used by the scan.

## Confidence

| Value | Meaning |
|---|---|
| `observed` | Seen live: an open connection |
| `declared` | Written in configuration: a proxy route, a Compose label |
| `inferred` | Deduced, e.g. from a variable such as `DATABASE_URL` |

When several sources agree, keep the strongest in this order: `observed`, `declared`, `inferred`. Keep all evidence.

## Node identity

IDs must survive a restart, so that two scans can be compared. Never use a PID or container ID in one.

| Kind | ID |
|---|---|
| Container | `container:<runtime>/<name>` |
| Compose project | `project:<name>` |
| Unit | `unit:<name>` |
| Standalone process | `process:<name>@<lowest listening port>` |
| Domain | `domain:<host>` |
| Job | `job:<source>#<name>` |
| External endpoint | `external:<host>:<port>` |

Nodes and edges are sorted by ID before being written.
