---
name: change-json-schema
description: Use for any change to boxray's JSON output, including new fields, node or edge kinds, attributes, ID formats, renames or removals. Covers version bumps and compatibility.
---

# Change the JSON output

Reference: `.agents/docs/json-output.md`.

1. **Check that it is needed.** Can a consumer already derive it? Does it belong in the documented `attributes` of a node?
2. **Check for secrets.** Could the new value carry a credential on some machine? See `.agents/docs/security.md`.
3. **Classify it.**

   | Change | Version |
   |---|---|
   | New optional field, attribute, node kind or edge kind | Minor |
   | Rename, removal, new type, new meaning, new ID format, optional to required | Major |

   A major change breaks every consumer. Confirm it with the maintainer before writing code, and first look for a way to add instead of replace.
4. **Update together, in one commit:**
   - `schema/boxray.v1.schema.json`
   - the types in `internal/report`, or in `internal/graph` for nodes, edges and diagnostics
   - the `schema_version` constant
   - the example and vocabulary in `.agents/docs/json-output.md`
5. **Regenerate** golden files with `go test ./internal/report -update` and read the diff. Only the intended change may appear.
6. **Check** that the output is still sorted, and that empty lists are written as `[]`.
7. **Mark the commit:** `feat(report): ...`, or `feat(report)!: ...` with a `BREAKING CHANGE:` footer explaining how to migrate.
