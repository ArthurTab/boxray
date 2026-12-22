import {describe, expect, it} from 'vitest'

import {parseScan} from './parseScan'

describe('parseScan', () => {
	it.each([
		['<html>', 'notJson'],
		['null', 'notScan'],
		['{"nodes": []}', 'notScan'],
		['{"schema_version": "2.0", "nodes": []}', 'version'],
	])('refuses %s', (text, code) => {
		expect(() => parseScan(text)).toThrow(expect.objectContaining({code}))
	})

	it('reads a file that lacks nearly everything', () => {
		const scan = parseScan('{"schema_version": "1.0", "nodes": [null, {"id": "a"}], "edges": [{"from": "a", "to": "gone"}]}')
		expect(scan.nodes.get('a')).toMatchObject({listens: [], attributes: {}})
		expect(scan.edges).toEqual([])
	})
})
