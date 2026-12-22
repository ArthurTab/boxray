# Changelog

What changes for users. Versions follow [Semantic Versioning](https://semver.org). Before 1.0.0, a minor version can break something.

## v0.1.0

The first release, for Linux and macOS, on amd64 and arm64.

- Scan a Linux machine, the current one or another over SSH, without writing anything on it.
- Find its services, containers, sites, databases, jobs, open ports and firewalls, and how they are connected.
- Look at the result as one diagram in the browser with `boxray ui`, in English or French.
- Save machines under a name, scan them again and keep their history.
- Use the result in scripts: it is a JSON file with a [documented format](.agents/docs/json-output.md).
