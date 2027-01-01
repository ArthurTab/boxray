export const en = {
	language: 'English',
	title: 'boxray: see what really runs on your server',
	description:
		'boxray scans a Linux machine over SSH and draws its services, containers, ports, sites and databases, and how they are connected. Read-only and open source.',
	skip: 'Skip to content',
	languages: 'Language',
	hero: {
		title: 'See what really runs on your server.',
		text: 'boxray looks inside a Linux machine over SSH and draws what it finds: sites, containers, databases, open ports, and the links between them.',
	},
	install: {
		copy: 'Copy',
		copied: 'Copied',
		note: 'Linux and macOS. Nothing to install on the server.',
	},
	xray: {
		slider: 'How much of the machine is open',
		hint: 'Drag to look inside',
		alt: 'Example of a machine: Caddy serves four sites, each linked to its containers and their databases.',
		altServices: 'SSH is open to other machines, and a service called old-bot keeps stopping.',
		services: 'services',
		failing: 'keeps stopping',
	},
	diagram: {
		title: 'The whole machine in one diagram',
		text: 'Follow a site from its domain to its database. Select anything to see how boxray knows about it.',
		alt: 'The page of boxray with the diagram of an example home server: Caddy and its sites on the left, each linked to its containers and their databases',
		enlarge: 'Open the image in full size',
		link: { name: 'Links', text: 'From configurations, open connections and addresses such as DATABASE_URL.' },
		port: { name: 'Open ports', text: 'Those that other machines can reach stand out from the private ones.' },
		problem: { name: 'Problems', text: 'Services that failed or keep restarting are shown in red.' },
	},
	usage: {
		title: 'If ssh works, boxray works',
		text: 'It runs on your own computer and uses the SSH configuration you already have.',
		scan: { name: 'Scan a server', text: 'Anything that ssh accepts, including the names in your ~/.ssh/config.' },
		open: { name: 'Look at the result', text: 'The diagram opens in your browser, served by your own computer.' },
		machines: {
			name: 'Or do it all from the page',
			text: 'Add your machines once, scan them again whenever you want, and keep the history.',
		},
	},
	detects: {
		title: 'What it finds',
		text: 'It reads each program the way that program describes itself.',
		rows: [
			['Containers', 'Docker and Podman, their health, restarts and volumes'],
			['Services', 'systemd services, sockets and timers, PM2, Supervisor'],
			['Proxies', 'Caddy, nginx, Traefik, Apache, HAProxy, Envoy, Varnish, Squid'],
			['Databases', 'PostgreSQL, MySQL, MariaDB, Redis, MongoDB, RabbitMQ, Elasticsearch'],
			['Network', 'Listening ports, firewalls, WireGuard, OpenVPN, Tailscale'],
			['Tunnels', 'Cloudflare Tunnel, Tailscale, ngrok, frp'],
			['Jobs', 'cron, timers, and which of them make backups or update a dynamic DNS'],
			['Security', 'fail2ban, CrowdSec, SSH passwords, expiry of certificates'],
			['Virtual machines', 'Proxmox, libvirt, LXC, Incus'],
			['Platforms', 'Coolify, Dokploy, CapRover, Dokku, CasaOS, Portainer'],
		],
	},
	safe: {
		title: 'It looks. It never touches.',
		text: 'boxray only runs a fixed list of read-only commands. Add -v to see each one.',
		before: 'On the server',
		after: 'In the result',
		facts: [
			['Secrets stay out', 'Passwords, tokens and the values of environment variables are not in the result.'],
			['Nothing leaves your computer', 'No account and no telemetry. The page contacts no other server.'],
			['Yours to share, or not', 'The result still describes your domains, ports and software. Think before you share it.'],
		],
	},
	end: {
		title: 'Open the box.',
		script: 'Read the script first',
		source: 'Source code on GitHub',
		license: 'Open source, under the MIT license.',
	},
}

export type Messages = typeof en
