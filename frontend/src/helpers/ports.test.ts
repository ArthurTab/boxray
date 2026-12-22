import {expect, it} from 'vitest'

import type {ScanNode} from '@/client/scan'

import {getPorts, isLocal} from './ports'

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

it('does not call a port open when the firewall blocks it', () => {
	const listens = [
		{address: '0.0.0.0', port: 22, protocol: 'tcp', firewall: 'limited'},
		{address: '0.0.0.0', port: 5432, protocol: 'tcp', firewall: 'blocked'},
		{address: '0.0.0.0', port: 8080, protocol: 'tcp', firewall: 'bypassed'},
	]
	expect(getPorts({listens} as ScanNode).filter(({open}) => open).map(({text}) => text)).toEqual(['22', '8080'])
})

it('gives each port once, open if any of its addresses is', () => {
	const listens = [
		{address: '127.0.0.1', port: 8080, protocol: 'tcp'},
		{address: '0.0.0.0', port: 8080, protocol: 'tcp'},
		{address: '*', port: 443, protocol: 'udp'},
		{address: '*', port: 443, protocol: 'tcp'},
		{address: '127.0.0.1', port: 53, protocol: 'udp'},
	]
	expect(getPorts({listens} as ScanNode)).toEqual([
		{text: '53/udp', open: false},
		{text: '443', open: true},
		{text: '8080', open: true},
	])
})
