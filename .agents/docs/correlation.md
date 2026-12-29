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

1. **Index** containers by ID, units by name, processes by PID, listeners by network namespace, the addresses of the machine.
2. **Assign owners.** A process belongs to its container if it has one, else to its unit, else it stands alone. Without cgroups, the main PID of a container and its descendants tell. Believe a container ID only if a runtime collector reported that container: users can name their own cgroups. Processes of an unreported container only appear if they listen on the machine itself, and one diagnostic counts those containers.
3. **Find shared namespaces.** Facts name a network namespace after one of its containers. A PID of container A in a namespace named after B means that A and B share it, and so does `NetOf`.
4. **Create nodes** for containers, Compose projects, units, standalone processes that listen or proxy, domains, jobs, and external endpoints. `listens` holds what the machine exposes: its own sockets and published ports, not ports inside a container's namespace.
5. **Resolve endpoints** (next section) for routes, dependencies and connections.
6. **Create edges**, merging duplicates and keeping the evidence of each. A node has no edge to itself.
7. **Prune** units with no listener and no edge, such as stock system units. An edge `triggers` only counts if the unit it points to is kept, otherwise every stock timer would stay. Containers and jobs are always kept, and so are databases, which may only have a Unix socket, units whose file is in `/etc/systemd/system`, as someone wrote them for this machine unless they are masked, and a few that matter without a port: CrowdSec, fail2ban and WireGuard. What a check found wrong is kept too. Pruned items are counted in the output, and `--all` keeps them.

## Resolving an endpoint

Given host, port, protocol and vantage, take the first that applies:

1. **Host is loopback, empty or unspecified (`0.0.0.0`):** the namespace of the vantage. On the machine, a published container port first, then a listener on that port. This order is what removes `docker-proxy`. In a container, the listener in its namespace, which can belong to another container.
2. **Host is `host.docker.internal` or `host.containers.internal`:** the machine, on any address but loopback.
3. **Host is a name, vantage is a container:** aliases, container names and service names on the networks that container is attached to. Never match across networks it does not share. Case does not matter, and `web.myapp_default` works like `web`. Several containers with the same name are replicas: each gets an edge.
4. **Host is a container IP:** that container. Network IPs can repeat across networks, so those the vantage is attached to come first.
5. **Host is an address of the machine**, including the gateways of Docker networks, or its name, alone or with `.local`, `.lan` or `.home`, from any vantage: a published port, then a listener.
6. **Host is a name without a dot, vantage is a container:** no edge, and `unresolved_value`. It is a container that is stopped, or on networks that are not known.
7. **Otherwise:** an external node, keyed by host and port.

A stopped container has no name, address or port. When 3 or 4 leads to a container whose namespace is shared, the container that really listens on the port is the target.

If that container has known listeners and none on the port, keep the edge and add `unresolved_value`.

Some programs hold a port for something else: systemd for a unit that is not started, `dockerd`, `docker-proxy`, `conmon`. They are never the target of an endpoint.

Match wildcard listeners (`0.0.0.0`, `::`, `*`) after exact addresses. A port published on one address only answers there. Treat IPv4-mapped IPv6 as IPv4.

If two unrelated candidates remain, create no edge and add an `ambiguous_endpoint` diagnostic listing them. If a route leads to the machine or its containers but nothing known listens there, create no edge and add `unresolved_value`, which says so when the listener exists but its process is hidden. A missing edge with an explanation is better than a wrong one.

## Exposure of ports

Each port of `listens` says who can reach it and what the firewall does with it. See `internal/graph/exposure.go`.

`reach` is about the address only, first match: `loopback`; `vpn`, on the interface of a `VPN` fact, unless the address is a public one; `interface`, all addresses but bound to one interface; `any`, all addresses; `private`; `public`. A router or the firewall of a hosting provider is not known, so `any` does not mean "from the Internet".

`firewall` is absent when it is not sure. A wrong "blocked" is worse than no answer.

1. Nothing for a socket of `dockerd` or `docker-proxy`, or the UDP port of `tailscaled`: they add their own rules before the others. Nothing for loopback, without exactly one active firewall for that version of IP, or if it is `Incomplete`.
2. A port that a runtime publishes is `bypassed` if the firewall names that runtime in `Bypass`: Docker redirects it before the rules for incoming traffic are read. Only for IPv4: over IPv6, `docker-proxy` may receive it on the machine, where rules apply. Otherwise nothing. A container on the network of the machine is an ordinary program.
3. Nothing for an address of a VPN that is `Exempt`: Tailscale puts its rules first.
4. Else follow the rules. One that depends on the source, or on an interface or address that the socket does not fix, may apply or not: what it does and what follows are both possible. All accept: `allowed`. All refuse: `blocked`. Both: `limited`.
5. `*` needs both versions of IP, and is `limited` if they differ. `::` may be for IPv6 only: nothing if they differ.
6. With an `Exempt` VPN, a socket on all addresses that is `blocked` becomes `limited`, and one on another address of the machine gets nothing: the VPN may lead there.

### Of domains

A domain has the `reach` of the addresses where its proxy serves it, `Listens` of the route: the widest, over all routes for that name, for wildcards and patterns that cover it, and for any name when they lead to the same program. A wrong "vpn" is worse than no answer, so only `vpn`, `public` and `any` are given, and nothing when:

- an address or a host is not known, or a file of the configuration is missing or not understood
- a tunnel publishes the domain. A tunnel whose routes are not known removes every `vpn`
- something on the machine routes to the proxy, itself included
- the address is loopback, as visitors must come through something else, or private, as a router or a hosting provider may lead a public address there
- the proxy is in a container that does not publish the port. Else, the address on the machine counts

What boxray cannot see can still lead there: a proxy on another machine of the VPN, or one here whose configuration is not readable.

### Who gets in

`limited_to` names the only ones that reach a port or a domain. All VPNs are the same here: an interface, from a `VPN` fact. Nothing depends on the tool.

- a port on the address of a VPN: that interface
- a port that the firewall limits: the interface or the source of each rule that accepts. Rules that refuse are ignored, as the list may be too long, never too short
- a domain: the same for the addresses where it is served, or else `From` of its routes, the rules of the proxy

A source inside the network of a VPN gets the name of its interface, and one around it, such as `10.0.0.0/8`, comes with it. The closest network around a source counts: a local network inside the range of a VPN is not that VPN.

Any user can run a proxy whose configuration has the sites of others. One that is not a system service is only believed about the ports where it listens.

The rules of a proxy are ignored when it may not see the address of visitors: in a container that accepts its own networks, of a user or in a swarm, and when it accepts the machine itself on another port than 80 and 443, where something such as sslh can be in front.

Nothing is said when a rule accepts anyone, an interface that is not a VPN, or a very large network, nor beyond 16 sources: that is a CDN rather than a few machines. The doubts of `reach` count too.

A VPN that ends elsewhere, such as on a router, is not known. Its addresses are listed like any others.

## Direction of connections

A connection is seen from both ends. The end whose local port has a listener is the server. Only the client end creates an edge, so clients outside the machine never appear: not the visitors of a site, nor the SSH session used by the scan.

Listeners and connections of `docker-proxy` are ignored. So is Docker's DNS server inside containers, at `127.0.0.11`.

A connection to the port of a declared route or dependency makes that edge `observed` instead of adding a `connects_to` edge beside it.

A process can start after processes were listed, or be gone while Linux still remembers its connection. If its network namespace belongs to a single container, the connection is attributed to that container. Otherwise it is ignored, and so are the external addresses of such connections: short visits to sites would change the result of each scan.

## Dependencies

A `Dependency` for a database or the like makes a `depends_on` edge, also to an external node. Any other, such as `APP_URL=https://app.example.com`, can be the public address of the program itself or a site mentioned by its image. It only makes an edge if it leads to something on the machine other than a proxy, and gives no diagnostic.

Variables of a database are ignored: Compose files often give one `env_file` to all services.

## Confidence

| Value | Meaning |
|---|---|
| `observed` | Seen live: a connection, open or closed within the last minute |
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
| Standalone process | `process:<name>@<lowest listening TCP port, else UDP>`, ignoring temporary UDP ports (32768 and above), or `process:<name>` for a proxy not seen listening |
| Domain | `domain:<host>` |
| Job | `job:<source>#<name>` |
| External endpoint | `external:<host>:<port>` |

Nodes and edges are sorted by ID before being written.

## Other rules

- **Unix sockets.** A route to a socket leads to the program that says it listens there, `fact.UnixSocket`, when both are on the machine or in the same container. A path means nothing elsewhere, even for a container on the network of the machine. Without a match, nothing is said here: the collector of the proxy counts these routes.
- **Applications of a process manager.** All that PM2 or Supervisor runs is in one unit. A process, or its nearest ancestor, with a `fact.App` is a node of its own. A container still comes first.
- **Guests.** The processes of a virtual machine or system container belong to the guest, never to a unit or container of the machine, even with the same name.
- **Certificates.** Only for domains that are already known, and not for those that a tunnel publishes. A name that matches exactly comes before a wildcard, which covers one label, then the latest expiry wins. Before all that, what root has comes first, then what service accounts and containers have, then users.
- **Details.** Attributes that a collector gives to a program. Such a unit is never pruned.
