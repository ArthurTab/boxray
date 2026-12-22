import {expect, it} from 'vitest'

import type {ScanNode} from '@/client/scan'

import {getPorts, isLocal, isPrivate} from './ports'

it.each([
	['127.0.0.53', true],
	['::1', true],
	['::ffff:127.0.0.1', true],
	['*', false],
	['::', false],
	['10.0.0.1', false],
])('knows if %s is local', (address, local) => {
	expect(isLocal(address)).toBe(local)
})

it('tells what the firewall and a VPN do to a port', () => {
	const listens = [
		{address: '0.0.0.0', port: 22, protocol: 'tcp', firewall: 'limited'},
		{address: '0.0.0.0', port: 5432, protocol: 'tcp', firewall: 'blocked'},
		{address: '0.0.0.0', port: 8080, protocol: 'tcp', firewall: 'bypassed'},
		{address: '10.8.0.1', port: 9000, protocol: 'tcp', reach: 'vpn'},
	]
	expect(getPorts({listens} as ScanNode).map(({text, access}) => [text, access])).toEqual([['22', 'limited'], ['5432', 'local'], ['8080', 'open'], ['9000', 'limited']])
})

it('gives each port once, as open as the most open of its addresses', () => {
	const listens = [
		{address: '127.0.0.1', port: 8080, protocol: 'tcp'},
		{address: '0.0.0.0', port: 8080, protocol: 'tcp'},
		{address: '*', port: 443, protocol: 'udp'},
		{address: '*', port: 443, protocol: 'tcp'},
		{address: '127.0.0.1', port: 53, protocol: 'udp'},
	]
	expect(getPorts({listens} as ScanNode)).toEqual([
		{text: '53/udp', access: 'local'},
		{text: '443', access: 'open'},
		{text: '8080', access: 'open'},
	])
})

it.each([
	['vpn', true],
	['private', false],
	['any', false],
	[undefined, false],
])('knows if a site with the reach %s is private', (reach, expected) => {
	expect(isPrivate({attributes: {reach}} as unknown as ScanNode)).toBe(expected)
})
