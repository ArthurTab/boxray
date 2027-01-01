import {readFileSync} from 'node:fs'

import {describe, expect, it} from 'vitest'

import {parseScan} from '@/helpers/parseScan'

import {buildDiagram} from './buildDiagram'
import {getHighlight} from './getHighlight'
import {placeDiagram} from './placeDiagram'

const diagram = buildDiagram(parseScan(readFileSync('tests/fixtures/scan.json', 'utf8')))
const CADDY = 'unit:caddy.service'
const WIKI = '<img src=x onerror=alert(1)>'

describe('buildDiagram', () => {
	it('puts what belongs together in a frame', () => {
		expect([...diagram.cards.values()].map(({group, title}) => [group, title])).toEqual([
			['', 'db.example.net:5432'],
			['', 'caddy'],
			['services', 'ssh'],
			['services', 'broken'],
			['project:myapp', 'web'],
			['project:myapp', 'api'],
			['project:myapp', 'db'],
			['project:myapp', 'migrate'],
			['', WIKI],
		])
	})

	it('lists what it leaves out', () => {
		expect(diagram.hidden.map(({name}) => name)).toEqual(['backup.sh', '192.0.2.1:443', 'talks.service', 'from-the-future'])
	})

	it('gives a proxy its sites, by where they lead', () => {
		expect(diagram.cards.get(CADDY)?.sites.map(({name}) => name)).toEqual([
			'wiki.example.com',
			'app.example.com',
			'shop.example.com',
			'www.example.com',
		])
	})

	it('draws one line for two ways to know about a link', () => {
		expect(diagram.lines.filter(({from, to}) => from === 'container:myapp-api-1' && to === 'container:myapp-db-1')).toHaveLength(1)
	})
})

describe('getHighlight', () => {
	const getTitles = (site?: string) => [...getHighlight(diagram, {id: CADDY, site}).cards].map(id => diagram.cards.get(id)?.title)

	it('follows a site only to its own programs', () => {
		expect(getTitles('domain:app.example.com')).toEqual(['caddy', 'web', 'api', 'db'])
		expect(getTitles('domain:wiki.example.com')).toEqual(['caddy', WIKI, 'db.example.net:5432'])
		expect(getTitles('domain:www.example.com')).toEqual(['caddy'])
	})

	it('shows who contacts a card', () => {
		expect(getHighlight(diagram, {id: 'container:myapp-db-1'}).cards).toEqual(new Set(['container:myapp-db-1', 'container:myapp-api-1']))
	})
})

describe('placeDiagram', () => {
	it('places everything, cards inside their frame', async () => {
		const {width, height, boxes, paths} = await placeDiagram(diagram, text => text.length * 7)
		for (const [id, {group}] of diagram.cards) {
			const card = boxes.get(id)!
			const frame = group ? boxes.get(group)! : {x: 0, y: 0, width, height}
			expect(card.x).toBeGreaterThanOrEqual(frame.x)
			expect(card.y).toBeGreaterThanOrEqual(frame.y)
			expect(card.x + card.width).toBeLessThanOrEqual(frame.x + frame.width)
			expect(card.y + card.height).toBeLessThanOrEqual(frame.y + frame.height)
		}
		expect(paths.size).toBe(diagram.lines.length)
	})

	it('accepts a machine where nothing was found', async () => {
		const empty = buildDiagram(parseScan('{"schema_version": "1.0", "nodes": []}'))
		expect((await placeDiagram(empty, () => 0)).boxes.size).toBe(0)
	})
})

describe('a VPN', () => {
	const node = (id: string, more = {}) => ({id, kind: id.split(':')[0], name: id.split(':')[1], ...more})
	const edge = (from: string, kind: string, to: string, domains?: string[]) => ({id: `${from}|${kind}|${to}`, from, to, kind, domains})
	const machine = buildDiagram(parseScan(JSON.stringify({
		schema_version: '1.5',
		nodes: [
			node('vpn:wg0', {attributes: {type: 'wireguard'}}), node('unit:wg-quick@wg0.service', {state: 'exited'}),
			node('unit:ssh.service', {listens: [{address: '0.0.0.0', port: 22, protocol: 'tcp', limited_to: ['wg0']}]}),
			node('unit:caddy.service'), node('domain:vault'), node('domain:shop'), node('container:vault'), node('container:shop'),
		],
		edges: [
			edge('unit:wg-quick@wg0.service', 'provides', 'vpn:wg0'),
			edge('vpn:wg0', 'gives_access_to', 'unit:ssh.service'), edge('vpn:wg0', 'gives_access_to', 'domain:vault'),
			edge('domain:vault', 'served_by', 'unit:caddy.service'), edge('domain:shop', 'served_by', 'unit:caddy.service'),
			edge('unit:caddy.service', 'routes_to', 'container:vault', ['vault']), edge('unit:caddy.service', 'routes_to', 'container:shop', ['shop']),
		],
	})))

	it('takes the place of what only makes it', () => {
		expect(machine.cards.get('vpn:wg0')).toMatchObject({title: 'WireGuard', note: 'wg0', group: ''})
		expect(machine.cards.has('unit:wg-quick@wg0.service')).toBe(false)
	})

	it('points out only what it gives access to', () => {
		const {cards, sites} = getHighlight(machine, {id: 'vpn:wg0'})
		expect(cards).toEqual(new Set(['vpn:wg0', 'unit:ssh.service', 'unit:caddy.service', 'container:vault']))
		expect(sites).toEqual(new Set(['domain:vault']))
	})

	it('is pointed out from its sites, and not from others', () => {
		expect(getHighlight(machine, {id: 'unit:caddy.service', site: 'domain:vault'}).cards).toContain('vpn:wg0')
		expect(getHighlight(machine, {id: 'unit:caddy.service', site: 'domain:shop'}).cards).not.toContain('vpn:wg0')
	})
})

describe('dynamic DNS', () => {
	it('is drawn, unlike other jobs', () => {
		const {cards} = buildDiagram(parseScan(JSON.stringify({
			schema_version: '1.6',
			nodes: [
				{id: 'job:a#duck.sh', kind: 'job', name: 'duck.sh', attributes: {ddns: 'duckdns'}},
				{id: 'job:a#backup.sh', kind: 'job', name: 'backup.sh'},
			],
		})))
		expect([...cards.values()]).toMatchObject([{title: 'duck.sh', note: 'DDNS (duckdns)', group: 'services', idle: false}])
	})
})
