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
