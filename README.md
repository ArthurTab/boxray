<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/images/diagram-dark.png">
    <img src="docs/images/diagram-light.png" alt="Diagram of a home server: Caddy and its sites on the left, each linked to its containers and their databases" width="900">
  </picture>
</p>

[![Build status](https://github.com/ArthurTab/boxray/actions/workflows/ci.yml/badge.svg)](https://github.com/ArthurTab/boxray/actions/workflows/ci.yml)
[![Go version](https://img.shields.io/github/go-mod/go-version/ArthurTab/boxray)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

# boxray

> See what really runs on your server.

boxray scans a Linux machine, finds its services, containers, ports, sites and scheduled jobs, and shows how they are connected. It runs from your own computer, over SSH, and installs nothing on the server.

**[Website](https://arthurtab.github.io/boxray/)**

## Table of contents

- [Features](#features)
- [Installing](#installing)
- [Usage](#usage)
- [What it detects](#what-it-detects)
- [Is it safe?](#is-it-safe)
- [Limits](#limits)
- [Docs](#docs)
- [Security reports](#security-reports)
- [Contributing](#contributing)
- [License](#license)

## Features

- **One diagram of the whole machine:** each site, the proxy that serves it, the containers behind it and their databases, grouped by project.
- **Nothing to install on the server:** if `ssh my-server` works, boxray works.
- **Read-only:** it never writes, restarts or changes anything there.
- **Open ports at a glance:** those that other machines can reach stand out.
- **Problems too, and what to do about them:** services that failed, databases open to everyone, certificates that nobody renews, ports that go around the firewall... Each comes with a way to fix it, which is up to you.
- **What changed since last time:** compare two scans of a machine, on the diagram or with `boxray diff`.
- **All your machines in one place:** add them once, then look at their diagrams and scan again whenever you want.
- **Private:** the result stays on your computer. No account, no telemetry.
- **Made for scripts as well:** the result is a JSON file with a [documented format](.agents/docs/json-output.md).

## Installing

boxray is a single program for Linux and macOS. This installs the latest version in `/usr/local/bin`, or updates it:

```bash
curl -fsSL https://arthurtab.github.io/boxray/install.sh | sh
```

You can read [the script](website/public/install.sh) first, or take the program from the [releases](https://github.com/ArthurTab/boxray/releases). To build it yourself, with [Go](https://go.dev/dl/) 1.26 or later:

```bash
go install github.com/ArthurTab/boxray/cmd/boxray@latest
```

To look around before scanning anything, open an example, of a machine at home or of a server with a VPN:

```bash
curl -fsSLO https://raw.githubusercontent.com/ArthurTab/boxray/main/examples/homelab.json
curl -fsSLO https://raw.githubusercontent.com/ArthurTab/boxray/main/examples/vps.json
boxray ui homelab.json
boxray ui vps.json
```

## Usage

Scan a server, then look at the result:

```bash
boxray scan --host my-server --ask-sudo-password -o server.json
boxray ui server.json
```

Or let the page do it: `boxray ui` lists your machines, adds one from its SSH address, scans it and keeps the history of its diagrams. When a password is needed, it gives you the command to run in a terminal.

The same from the command line, where the name is enough from the second time:

```bash
boxray scan --save pi --host my-server --ask-sudo-password
boxray scan --save pi --ask-sudo-password
boxray machines
```

`boxray diff pi` tells what changed between its last two scans, and prints nothing if nothing did. A scheduled job can use that to warn you:

```bash
boxray scan --save pi && boxray diff pi
```

The scans are in `~/.local/share/boxray`, or in `$XDG_DATA_HOME/boxray`.

`--host` takes anything that `ssh` accepts, including the names in your `~/.ssh/config`. Without it, boxray scans the Linux machine where it runs.

| Option of `scan` | Effect |
|---|---|
| `--ask-sudo-password` | Read as administrator, and ask for the password |
| `--sudo` | The same, when `sudo` needs no password |
| `--sample 30s` | Watch connections for 30 seconds, to find those that are brief |
| `--only caddy,cron` | Run only these service collectors, besides the base ones |
| `--skip podman` | Skip these collectors |
| `-v` | Show each command that runs on the server |

Without administrator rights the scan works, but misses parts of the machine and says so. `boxray scan -h` lists all options.

## What it detects

| | |
|---|---|
| **Containers** | Docker, Podman, also without root; their health, restarts and volumes |
| **Services** | systemd services, sockets and timers |
| **Proxies** | Caddy, FrankenPHP, nginx, Traefik, Apache, HAProxy, Envoy, Varnish, Squid, and PHP-FPM behind them |
| **Databases** | PostgreSQL, MySQL, MariaDB, Redis, MongoDB, RabbitMQ, Elasticsearch, MinIO and others |
| **Jobs** | cron, and which jobs, timers and containers make backups or update a dynamic DNS such as DuckDNS |
| **Programs** | What PM2 and Supervisor run |
| **Security** | Jails of fail2ban, collections of CrowdSec, whether SSH accepts passwords, expiry of certificates from certbot, acme.sh and Caddy |
| **Guests** | Virtual machines and containers of Proxmox, libvirt, LXC and Incus |
| **File shares** | NFS, Samba |
| **Network** | Listening ports, who can reach them, open connections, rules of UFW, firewalld, nftables and iptables, private networks of WireGuard, OpenVPN and Tailscale, and what is only open to them |
| **Without an open port** | Cloudflare Tunnel, Tailscale serve and funnel, ngrok, frp |
| **Platforms** | Coolify projects, environments and resources; what Dokploy, CapRover, Dokku, CasaOS and Portainer deployed |

Links come from three places: configurations, connections that are open during the scan, and the addresses in environment variables such as `DATABASE_URL`. Select anything in the diagram to see how boxray knows about it.

## Is it safe?

- boxray only runs a fixed list of read-only commands. `-v` shows them.
- Passwords, tokens and the values of environment variables are left out of the result. Of an address such as `postgres://user:password@db/app`, only the host and the port are kept.
- The result still describes your machine: its domains, ports and software. Think before you share it.
- `boxray ui` only listens on your own computer, and its page contacts no other server. It scans with your own SSH configuration, and never asks for a password or stores one.

The details are in [the security notes](.agents/docs/security.md).

## Limits

- One machine in each diagram, and Linux only for the machine that is scanned.
- Of the firewalls, boxray reads UFW, firewalld, nftables and iptables, with `--sudo`. When a rule is too complex, it says that it does not know. What a router or a hosting provider lets through is not known.
- Traefik files that are templates, and routes that it gets from another program, are only known when its API is enabled.
- Containers that users run without root are found while their user has a session, with `--sudo` for other users than yours. Podman does not say which ports those publish.

## Docs

- [Command line](.agents/docs/cli.md)
- [JSON format](.agents/docs/json-output.md)
- [Architecture](.agents/docs/architecture.md)
- [Collectors](.agents/docs/collectors.md)
- [Frontend](.agents/docs/frontend.md)
- [Roadmap](.agents/docs/roadmap.md)

## Security reports

Please do not open a public issue for a vulnerability. Use "Report a vulnerability" in the [Security tab](https://github.com/ArthurTab/boxray/security) of the repository instead.

## Contributing

Bug reports, ideas and pull requests are welcome. Before you start:

- Read [the code style](.agents/docs/code-style.md) and [how to test](.agents/docs/testing.md).
- To support a new program, start with [collectors](.agents/docs/collectors.md). The diagram needs no change.
- Never put a real scan in an issue or a test without removing names, domains and addresses.

```bash
go test ./...
cd frontend && pnpm install && pnpm lint && pnpm typecheck && pnpm test:unit
```

## License

boxray is licensed under [MIT](LICENSE).

The page of `boxray ui` includes other open source software under its own licenses, among them [ELK](https://github.com/kieler/elkjs) (EPL-2.0) and the typeface Instrument Sans (OFL-1.1). The main ones are listed at the top of [`frontend/index.html`](frontend/index.html). Logos belong to their owners.
