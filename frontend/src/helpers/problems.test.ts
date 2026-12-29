import {readFileSync} from 'node:fs'

import {expect, it} from 'vitest'

import type {ScanNode} from '@/client/scan'

import {parseScan} from './parseScan'
import {getProblems, isActive} from './problems'

const example = readFileSync('tests/fixtures/scan.json', 'utf8')

it('puts what is serious first', () => {
	const problems = getProblems(parseScan(example))
	expect(problems.map(({serious, key, text, node, collector}) => [serious, key ?? text, node?.name ?? collector])).toEqual([
		[true, 'keeps stopping: it was waiting to be started again.', 'broken.service'],
		[true, 'collectorFailed', 'podman'],
		[false, 'This machine has databases, and boxray sees nothing that makes backups of them.', undefined],
		[false, '1 listeners belong to no process, such as those of the kernel: 51820/udp', 'socket'],
	])
})

it('says when the scan could not see everything', () => {
	const problems = getProblems(parseScan(example.replace('"elevated": true', '"elevated": false')))
	expect(problems.map(({key}) => key)).toContain('notElevated')
})

it('says when nothing was looked for', () => {
	const getKeys = (more: object) => getProblems(parseScan(JSON.stringify({schema_version: '1.5', nodes: [], ...more}))).map(({key}) => key)
	expect(getKeys({})).toEqual(['olderResult'])
	expect(getKeys({problems: []})).toEqual([])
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
