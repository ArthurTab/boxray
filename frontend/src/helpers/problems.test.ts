import {readFileSync} from 'node:fs'

import {expect, it} from 'vitest'

import {parseScan} from './parseScan'
import {getProblems} from './problems'

const example = readFileSync('tests/fixtures/scan.json', 'utf8')

it('puts what is broken first', () => {
	const problems = getProblems(parseScan(example))
	expect(problems.map(({key, text, node, collector}) => [key ?? text, node?.name ?? collector])).toEqual([
		['restarting', 'broken.service'],
		['collectorFailed', 'podman'],
		['1 listeners belong to no process', 'socket'],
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
