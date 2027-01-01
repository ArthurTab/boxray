# JSON output

JSON is the only output format. Other tools will parse it, so it is a public API. Use the `change-json-schema` skill to modify it.

```json
{
  "schema_version": "1.6",
  "boxray_version": "0.1.0",
  "scan": {
    "started_at": "2027-01-10T18:00:00Z",
    "duration_ms": 2140,
    "transport": "ssh",
    "elevated": true
  },
  "host": {
    "name": "pi",
    "os": "debian",
    "kernel": "6.12.0",
    "arch": "arm64"
  },
  "nodes": [
    {
      "id": "container:docker/myapp-web-1",
      "kind": "container",
      "name": "myapp-web-1",
      "parent": "project:myapp",
      "state": "running",
      "listens": [{ "address": "0.0.0.0", "port": 3000, "protocol": "tcp", "reach": "any", "firewall": "bypassed" }],
      "attributes": { "image": "ghcr.io/acme/web:1.4" }
    },
    { "id": "domain:app.example.com", "kind": "domain", "name": "app.example.com" },
    { "id": "project:myapp", "kind": "project", "name": "myapp" },
    { "id": "unit:caddy.service", "kind": "unit", "name": "caddy.service", "state": "running" }
  ],
  "edges": [
    {
      "id": "domain:app.example.com|served_by|unit:caddy.service",
      "from": "domain:app.example.com",
      "to": "unit:caddy.service",
      "kind": "served_by",
      "confidence": "declared",
      "evidence": [{ "collector": "caddy", "detail": "route" }]
    },
    {
      "id": "unit:caddy.service|routes_to|container:docker/myapp-web-1",
      "from": "unit:caddy.service",
      "to": "container:docker/myapp-web-1",
      "kind": "routes_to",
      "confidence": "declared",
      "domains": ["app.example.com"],
      "evidence": [{ "collector": "caddy", "detail": "localhost:3000" }]
    }
  ],
  "firewalls": [
    {
      "tool": "ufw",
      "family": "ipv4",
      "active": true,
      "incoming": "deny",
      "bypassed_by": ["docker"],
      "rules": [{ "action": "allow", "protocol": "tcp", "ports": "22", "from": "10.0.0.0/8" }]
    }
  ],
  "problems": [
    {
      "code": "port_bypasses_firewall",
      "level": "warning",
      "collector": "ufw",
      "node": "container:docker/myapp-web-1",
      "message": "has a port that is open to everyone, although the firewall does not let everyone in there: containers go around the firewall.",
      "fix": "Publish the port on 127.0.0.1 if only this machine needs it."
    }
  ],
  "collectors": [
    { "name": "caddy", "status": "ok", "duration_ms": 35 },
    { "name": "nginx", "status": "absent", "duration_ms": 1 },
    { "name": "socket", "status": "partial", "duration_ms": 80 }
  ],
  "diagnostics": [
    {
      "level": "warning",
      "code": "permission_denied",
      "collector": "socket",
      "message": "3 listeners have no known process; run with --sudo for a complete result"
    }
  ],
  "pruned": 41
}
```

## Vocabulary

- **Node kinds:** `container`, `project`, `unit`, `process`, `domain`, `job`, `external` and, since 1.3, `guest`: a virtual machine or a system container, such as `guest:vm/100` or `guest:container/web`, and, since 1.5, `vpn`: a private network that the machine is part of, by its interface, such as `vpn:wg0`
- **Edge kinds:** `served_by` (domain to proxy), `routes_to` (proxy to upstream), `connects_to` (client to server), `depends_on` (declared dependency), `triggers` (timer or socket to unit) and, since 1.5, `provides` (program to the VPN that it makes) and `gives_access_to` (VPN to a node that has a port, or a domain, that is not open to everyone)
- **Collector status:** `ok`, `partial`, `absent`, `failed`, `skipped`
- **Rootless containers**, listed since 1.3, have the name of their user in their ID and in that of their project: `container:docker/alice/web`, `project:alice/shop`
- **Containment** is `parent`, not an edge.
- **A datastore** is a node with `attributes.datastore` set to its engine, not a separate kind. Several engines in one container are sorted and separated by commas.

| Attribute | On | Since |
|---|---|---|
| `image` | containers | 1.0 |
| `datastore` | any node | 1.0 |
| `schedule`, `user` | jobs: as written in the crontab, or `@daily` for `/etc/cron.daily` | 1.1 |
| `managed_by`, `managed_project`, `environment`, `resource`, `resource_type` | containers that a platform such as `coolify` manages, and Compose projects for what all their containers share | 1.2 |
| `through` | domains that need no open port: `cloudflare_tunnel`, `tailscale_funnel` (on the Internet), `tailscale_serve` (in the tailnet) and, since 1.3, `ngrok` and `frp` (on the Internet), sorted and separated by commas | 1.2 |
| `health` | containers with a health check: `starting`, `healthy` or `unhealthy` | 1.3 |
| `restarts` | containers that their runtime started again, how many times | 1.3 |
| `volumes` | containers: named volumes and paths of the machine, sorted and separated by commas | 1.3 |
| `managed_by` | also programs that `pm2` or `supervisor` runs, and guests: `libvirt`, `proxmox`, `lxc`, `incus`, `lxd` | 1.3 |
| `type` | guests: `vm` or `container`. Since 1.5, VPNs: `wireguard`, `tailscale` or `openvpn` | 1.3 |
| `certificate_expires`, `certificate_by` | domains for which `certbot`, `acme.sh` or, since 1.4, `caddy` has a certificate on the machine: until when it is valid, in RFC 3339. Visitors may get another one | 1.3 |
| `certificate_issued` | the same: since when, to tell how long before the end is late for a renewal | 1.4 |
| `jails`, `collections` | the unit or container of fail2ban, of CrowdSec: what they watch | 1.3 |
| `peers` | the unit of a WireGuard interface and, since 1.5, its VPN: how many | 1.3 |
| `shares` | the unit or container of an NFS or Samba server: directories, or names of shares | 1.3 |
| `reach` | domains: who can reach the addresses where their proxy serves them, `vpn`, `public` or `any`, as in `listens`. Absent when it is not sure, which includes private addresses: a router or a hosting provider may lead a public one there. Firewalls and rules of the proxy itself are not considered | 1.4 |
| `limited_to` | domains: the only ones that get there, as in `listens` but separated by commas | 1.5 |
| `limited_by` | the same: what stops the others, among `address` (the site is only served on that of a VPN), `firewall` and `proxy` (rules of the proxy) | 1.5 |
| `backup` | jobs, units and containers that make backups: the tool | 1.3 |
| `ddns` | jobs, units, containers and programs that keep a domain on the changing address of the machine: the tool or the service, such as `ddclient` or `duckdns` | 1.6 |
| `custom` | units whose file is in `/etc/systemd/system`, so not from a package: `yes` | 1.6 |
| `root_login`, `password_login` | the unit of the SSH server: `yes`, `no`, and `key_only` for root | 1.3 |

A program that `pm2` or `supervisor` runs is, since 1.3, a node of its own, `process:pm2/alice/api`, instead of a part of the unit of its manager.

Since 1.2, an entry of `listens` can have:

- `interface`: the one that the port is bound to, or that holds the address
- `reach`: `loopback`, `vpn`, `interface`, `private`, `public` or `any`, firewalls aside
- `firewall`: `allowed`, `blocked`, `limited` (some sources, interfaces or addresses) or `bypassed`. Absent means unknown, not open. See [correlation](correlation.md#exposure-of-ports)
- `limited_to`, since 1.5: the only ones that can reach the port, as interfaces of VPNs, IPs and CIDRs. It can list too many, never too few. Absent when others can, or when it is not known

`firewalls`, since 1.2, is absent when none is known. There is one entry for each tool and version of IP. The first of its `rules` that matches wins, and `incoming` applies to the rest; a field that is missing in a rule means "any". `incomplete` says that something else can decide.

`problems`, since 1.6, is what boxray found wrong, the worst first. When it is missing, the result is older and nothing was looked for.

- `code` is stable. `message` and `fix` are for people, in English, and can be reworded.
- `level` is `critical`, `warning` or `info`: see [checks](collectors.md#checks)
- `node` is the ID of a node. Without it, the problem is about the whole machine, and `message` is a whole sentence. Otherwise it goes after the name of the node.
- They are about the machine. What the scan itself could not do is in `diagnostics`.

## Rules

- Field names are `snake_case`. Times are RFC 3339 in UTC.
- `firewalls` is sorted by tool, then family. Its `rules` keep their order, which matters.
- `nodes`, `edges`, `problems`, `collectors` and `diagnostics` are always present, as `[]` when empty.
- Optional scalar fields are omitted, not `null`.
- `diagnostics[].collector` is optional: it is absent when correlation reports the diagnostic.
- `listens` is what the machine exposes. A port that is only open inside the network of a container is not listed.
- `attributes` maps strings to strings and holds only documented keys. It is not a dump of `docker inspect`.
- Consumers must ignore unknown fields and unknown enum values.
- Output is sorted, so two scans of an unchanged machine differ only in `scan`, durations and live connections.

## Versioning

`schema_version` is `MAJOR.MINOR`, independent of the boxray version.

- **Minor:** a new optional field, node kind, edge kind or attribute.
- **Major:** a removed or renamed field, a changed type or meaning, a changed ID format.

The formal schema lives in `schema/boxray.v1.schema.json`. Tests validate every golden file against it. It rejects unknown fields and enum values, so that an undocumented one fails the tests. Decide whether to relax that before publishing it in step 8: a consumer validating with the 1.0 schema would reject 1.1 output.
