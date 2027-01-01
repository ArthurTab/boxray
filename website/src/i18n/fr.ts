import type { Messages } from './en'

export const fr: Messages = {
	language: 'Français',
	title: 'boxray : voyez ce qui tourne vraiment sur votre serveur',
	description:
		'boxray scanne une machine Linux en SSH et dessine ses services, conteneurs, ports, sites et bases de données, avec leurs liens. En lecture seule et open source.',
	skip: 'Aller au contenu',
	languages: 'Langue',
	hero: {
		title: 'Voyez ce qui tourne vraiment sur votre serveur.',
		text: 'boxray regarde dans une machine Linux en SSH et dessine ce qu’il y trouve : sites, conteneurs, bases de données, ports ouverts, et les liens entre eux.',
	},
	install: {
		copy: 'Copier',
		copied: 'Copié',
		note: 'Linux et macOS. Rien à installer sur le serveur.',
	},
	xray: {
		slider: 'Part de la machine qui est ouverte',
		hint: 'Glissez pour voir dedans',
		alt: 'Exemple de machine : Caddy sert quatre sites, chacun relié à ses conteneurs et à leurs bases de données.',
		altServices: 'SSH est ouvert aux autres machines, et un service nommé old-bot s’arrête sans cesse.',
		services: 'services',
		failing: 's’arrête sans cesse',
	},
	diagram: {
		title: 'Toute la machine dans un seul schéma',
		text: 'Suivez un site de son domaine à sa base de données. Sélectionnez un élément pour savoir d’où boxray tient l’information.',
		alt: 'La page de boxray avec le schéma d’un serveur domestique d’exemple : Caddy et ses sites à gauche, chacun relié à ses conteneurs et à leurs bases de données',
		enlarge: 'Ouvrir l’image en grand',
		link: { name: 'Les liens', text: 'Tirés des configurations, des connexions ouvertes et d’adresses comme DATABASE_URL.' },
		port: { name: 'Les ports ouverts', text: 'Ceux que d’autres machines peuvent atteindre se distinguent des ports privés.' },
		problem: { name: 'Les problèmes', text: 'Les services en échec ou qui redémarrent sans cesse sont en rouge.' },
	},
	usage: {
		title: 'Si ssh marche, boxray marche',
		text: 'Il tourne sur votre ordinateur et utilise la configuration SSH que vous avez déjà.',
		scan: { name: 'Scannez un serveur', text: 'Tout ce que ssh accepte, y compris les noms de votre ~/.ssh/config.' },
		open: { name: 'Regardez le résultat', text: 'Le schéma s’ouvre dans votre navigateur, servi par votre propre ordinateur.' },
		machines: {
			name: 'Ou faites tout depuis la page',
			text: 'Ajoutez vos machines une fois, rescannez-les quand vous voulez et gardez l’historique.',
		},
	},
	detects: {
		title: 'Ce qu’il trouve',
		text: 'Il lit chaque programme comme ce programme se décrit lui-même.',
		rows: [
			['Conteneurs', 'Docker et Podman, leur santé, leurs redémarrages et leurs volumes'],
			['Services', 'Services, sockets et timers systemd, PM2, Supervisor'],
			['Proxys', 'Caddy, nginx, Traefik, Apache, HAProxy, Envoy, Varnish, Squid'],
			['Bases de données', 'PostgreSQL, MySQL, MariaDB, Redis, MongoDB, RabbitMQ, Elasticsearch'],
			['Réseau', 'Ports en écoute, pare-feu, WireGuard, OpenVPN, Tailscale'],
			['Tunnels', 'Cloudflare Tunnel, Tailscale, ngrok, frp'],
			['Tâches', 'cron, timers, et celles qui font des sauvegardes ou mettent à jour un DNS dynamique'],
			['Sécurité', 'fail2ban, CrowdSec, mots de passe SSH, expiration des certificats'],
			['Machines virtuelles', 'Proxmox, libvirt, LXC, Incus'],
			['Plateformes', 'Coolify, Dokploy, CapRover, Dokku, CasaOS, Portainer'],
		],
	},
	safe: {
		title: 'Il regarde. Il ne touche à rien.',
		text: 'boxray n’exécute qu’une liste fixe de commandes en lecture seule. Ajoutez -v pour voir chacune d’elles.',
		before: 'Sur le serveur',
		after: 'Dans le résultat',
		facts: [
			['Les secrets restent dehors', 'Mots de passe, jetons et valeurs des variables d’environnement ne sont pas dans le résultat.'],
			['Rien ne quitte votre ordinateur', 'Ni compte ni télémétrie. La page ne contacte aucun autre serveur.'],
			['À vous de le partager, ou non', 'Le résultat décrit quand même vos domaines, vos ports et vos logiciels. Réfléchissez avant de le partager.'],
		],
	},
	end: {
		title: 'Ouvrez la boîte.',
		script: 'Lire le script avant',
		source: 'Code source sur GitHub',
		license: 'Open source, sous licence MIT.',
	},
}
