# JSON output

JSON is the only output format. Other tools will parse it, so it is a public API. Use the `change-json-schema` skill to modify it.

```json
{
  "schema_version": "1.1",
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
      "listens": [{ "address": "0.0.0.0", "port": 3000, "protocol": "tcp" }],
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

- **Node kinds:** `container`, `project`, `unit`, `process`, `domain`, `job`, `external`
- **Edge kinds:** `served_by` (domain to proxy), `routes_to` (proxy to upstream), `connects_to` (client to server), `depends_on` (declared dependency), `triggers` (timer or socket to unit)
- **Collector status:** `ok`, `partial`, `absent`, `failed`, `skipped`
- **Containment** is `parent`, not an edge.
- **A datastore** is a node with `attributes.datastore` set to its engine, not a separate kind. Several engines in one container are sorted and separated by commas.

| Attribute | On | Since |
|---|---|---|
| `image` | containers | 1.0 |
| `datastore` | any node | 1.0 |
| `schedule`, `user` | jobs: as written in the crontab, or `@daily` for `/etc/cron.daily` | 1.1 |

## Rules

- Field names are `snake_case`. Times are RFC 3339 in UTC.
- `nodes`, `edges`, `collectors` and `diagnostics` are always present, as `[]` when empty.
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
