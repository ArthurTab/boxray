import {readFileSync} from 'node:fs'

import {expect, it} from 'vitest'

import type {Changes} from '@/client/changes'
import type {ScanEdge, ScanNode} from '@/client/scan'

import {buildDiagram} from './diagram/buildDiagram'
import {countChanges, getMarks, getOwnLinks, mergeChanges} from './mergeChanges'
import {parseScan} from './parseScan'

const scan = parseScan(readFileSync('tests/fixtures/scan.json', 'utf8'))
const WEB = 'container:myapp-web-1'
const CADDY = 'unit:caddy.service'

// As boxray writes them: what is empty is left out.
const node = (id: string, kind: string, more = {}) => ({id, kind, name: id.split(':')[1], ...more}) as ScanNode
const edge = (from: string, kind: string, to: string, more = {}) => ({id: `${from}|${kind}|${to}`, from, to, kind, confidence: 'declared', ...more}) as ScanEdge
const changes: Changes = {
	added: [scan.nodes.get(WEB)!],
	removed: [node('container:old', 'container', {parent: 'project:gone'}), node('project:gone', 'project'), node('domain:old.org', 'domain')],
	changed: [{node: scan.nodes.get(CADDY)!, fields: []}, {node: node(':ufw ipv4', 'firewall', {id: ''}), fields: []}],
	links_added: [],
	links_removed: [
		edge('domain:old.org', 'served_by', CADDY),
		edge(CADDY, 'routes_to', 'container:old', {domains: ['old.org']}),
		edge(CADDY, 'routes_to', 'container:myapp-db-1'),
	],
	found: null,
	solved: [],
	doubts: [],
}

it('draws what is gone next to what is there', () => {
	const {cards, groups, lines} = buildDiagram(mergeChanges(scan, changes), getMarks(changes))
	expect(cards.get('container:old')?.marks).toEqual(new Map([['container:old', 'removed']]))
	expect(cards.get(WEB)?.marks.get(WEB)).toBe('added')
	expect(cards.get(CADDY)?.marks).toEqual(new Map([[CADDY, 'changed'], ['domain:old.org', 'removed']]))
	expect(groups.map(({id}) => id)).toContain('project:gone')
	expect(lines.find(({to}) => to === 'container:old')).toMatchObject({site: 'domain:old.org', mark: 'removed'})
	expect(lines.filter(({mark}) => mark)).toHaveLength(2)
})

it('leaves the scan itself alone', () => {
	mergeChanges(scan, changes)
	expect(scan.nodes.has('container:old')).toBe(false)
	expect([...buildDiagram(scan).cards.values()].every(({marks}) => marks.size === 0)).toBe(true)
})

it('does not repeat the links of what is new or gone', () => {
	expect(getOwnLinks(changes).map(({edge}) => edge.to)).toEqual(['container:myapp-db-1'])
	expect(countChanges(changes)).toBe(7)
})
