import {readFileSync} from 'node:fs'

import {expect, it} from 'vitest'

import type {ScanNode} from '@/client/scan'

import {parseScan} from './parseScan'
import {getProblems, isActive} from './problems'

const example = readFileSync('tests/fixtures/scan.json', 'utf8')

it('puts what is broken first', () => {
	const problems = getProblems(parseScan(example))
	expect(problems.map(({key, text, node, collector}) => [key ?? text, node?.name ?? collector])).toEqual([
		['restarting', 'broken.service'],
		['collectorFailed', 'podman'],
		['1 listeners belong to no process, such as those of the kernel: 51820/udp', 'socket'],
	])
})

it('says when the scan could not see everything', () => {
	const problems = getProblems(parseScan(example.replace('"elevated": true', '"elevated": false')))
	expect(problems.map(({key}) => key)).toContain('notElevated')
})

it('points at databases that anyone can reach', () => {
	const getKeys = (firewall?: string, active = true) => getProblems(parseScan(JSON.stringify({
		schema_version: '1.2',
		nodes: [{id: 'a', name: 'db', attributes: {datastore: 'postgres'}, listens: [{address: '0.0.0.0', port: 5432, protocol: 'tcp', reach: 'any', firewall}]}],
		firewalls: [{tool: 'ufw', family: 'ipv4', active}],
	}))).map(({key}) => key)
	expect(getKeys('bypassed')).toEqual(['databaseOpen'])
	expect(getKeys('blocked')).toEqual([])
	expect(getKeys(undefined, false)).toEqual(['databaseOpen', 'firewallOff'])
})

it('watches health, certificates and the login of root', () => {
	const getKeys = (attributes: Record<string, string>, state?: string) => getProblems(parseScan(JSON.stringify({
		schema_version: '1.3',
		scan: {started_at: '2026-03-01T00:00:00Z'},
		nodes: [{id: 'a', name: 'a', kind: 'container', state, attributes}],
	}))).map(({key}) => key)
	expect(getKeys({health: 'unhealthy'}, 'running')).toEqual(['unhealthy'])
	expect(getKeys({health: 'unhealthy'}, 'exited')).toEqual([])
	expect(getKeys({certificate_expires: '2026-02-28T00:00:00Z'})).toEqual(['certificateExpired'])
	expect(getKeys({certificate_expires: '2026-03-10T00:00:00Z'})).toEqual(['certificateSoon'])
	expect(getKeys({certificate_expires: '2026-04-10T00:00:00Z'})).toEqual([])
	expect(getKeys({certificate_expires: 'x'})).toEqual([])
	// 6 days, then 90
	expect(getKeys({certificate_issued: '2026-02-26T00:00:00Z', certificate_expires: '2026-03-04T00:00:00Z'})).toEqual([])
	expect(getKeys({certificate_issued: '2026-02-23T12:00:00Z', certificate_expires: '2026-03-01T12:00:00Z'})).toEqual(['certificateSoon'])
	expect(getKeys({certificate_issued: '2025-12-10T00:00:00Z', certificate_expires: '2026-03-10T00:00:00Z'})).toEqual(['certificateSoon'])
	expect(getKeys({root_login: 'yes'})).toEqual(['rootPassword'])
	expect(getKeys({root_login: 'key_only'})).toEqual([])
})

it.each([
	['unit', 'exited', true],
	['unit', 'dead', false],
	['container', 'exited', false],
	['container', 'running', true],
	['container', undefined, true],
])('knows if a %s that is %s is active', (kind, state, active) => {
	expect(isActive({kind, state} as ScanNode)).toBe(active)
})
