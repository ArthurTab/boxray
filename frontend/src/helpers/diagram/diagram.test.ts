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
