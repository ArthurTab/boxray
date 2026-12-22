import {expect, it} from 'vitest'

import {translateMessage} from '@/i18n'

it.each([
	['ss is not installed (package iproute2)', 'ss n\'est pas installé (paquet iproute2).'],
	['1 listeners belong to no process, such as those of the kernel: 51820/udp', 'Ports ouverts qui n\'appartiennent à aucun programme, comme ceux du noyau : 1 (51820/udp).'],
	['caddy in container web: its configuration is not readable', 'caddy dans le conteneur web : Pas le droit de lire sa configuration.'],
	['nginx in nginx.service: 2 of its configuration files are not readable', 'nginx dans nginx.service : Fichiers de sa configuration sans droit de lecture : 2.'],
	['caddy routes to localhost:3000, where nothing known listens', 'caddy envoie des requêtes à localhost:3000, où rien de connu n\'écoute.'],
	['caddy routes to app:80, which could be a or b or c', 'caddy envoie des requêtes à app:80, qui peut être a ou b ou c.'],
	['DATABASE_URL of web leads to port 5432, where no socket is visible', 'DATABASE_URL de web mène au port 5432, où aucun socket n\'est visible.'],
	['connection to 127.0.0.1:80', 'connexion à 127.0.0.1:80'],
	['limited by address, proxy', 'limité par l\'adresse et le proxy'],
	['DATABASE_URL', 'DATABASE_URL'],
	['something that a newer boxray says', 'something that a newer boxray says'],
])('translates "%s"', (text, french) => {
	expect(translateMessage(text, 'fr')).toBe(french)
	expect(translateMessage(text, 'en')).toBe(text)
})

it('does not take long for a hostile text', () => {
	const start = performance.now()
	translateMessage(' routes to x, which could be '.repeat(17) + '\n', 'fr')
	translateMessage(' of  leads to port 1, '.repeat(10_000), 'fr')
	expect(performance.now() - start).toBeLessThan(500)
})
