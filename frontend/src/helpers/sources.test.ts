import {expect, it} from 'vitest'

import {parseScan} from './parseScan'
import {getSources} from './sources'

const scan = parseScan(JSON.stringify({
	schema_version: '1.5',
	nodes: [
		{id: 'vpn:wg0', kind: 'vpn', name: 'wg0', attributes: {type: 'wireguard'}},
		{id: 'vpn:new0', kind: 'vpn', name: 'new0', attributes: {type: 'some_new_vpn'}},
	],
}))

it('names who can get in, with any VPN', () => {
	expect(getSources(scan, ['wg0', 'new0', '10.0.0.0/8', '172.32.0.1', 'fd00::/8', '198.51.100.7'])).toEqual([
		{kind: 'vpn', tool: 'WireGuard', name: 'wg0'},
		{kind: 'vpn', tool: 'Some new vpn', name: 'new0'},
		{kind: 'network', name: '10.0.0.0/8'},
		{kind: 'address', name: '172.32.0.1'},
		{kind: 'network', name: 'fd00::/8'},
		{kind: 'address', name: '198.51.100.7'},
	])
})
