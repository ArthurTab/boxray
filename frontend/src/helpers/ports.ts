import type {ScanNode} from '@/client/scan'

export interface Port {
	text: string
	/** Other machines can reach it, as far as is known. */
	open: boolean
}

export function isLocal(address: string): boolean {
	const plain = address.replace(/^::ffff:/i, '')
	return plain === '::1' || plain.startsWith('127.')
}

/** The ports of a node, once each: "::" and "0.0.0.0" are the same to a reader. */
export function getPorts(node: ScanNode): Port[] {
	const found = new Map<string, boolean>()
	for (const {address, port, protocol, firewall} of node.listens.toSorted((a, b) => a.port - b.port)) {
		const text = protocol === 'tcp' ? String(port) : `${port}/${protocol}`
		found.set(text, found.get(text) || (!isLocal(address) && firewall !== 'blocked'))
	}
	return [...found]
		// 443/udp next to 443 is only HTTP/3.
		.filter(([text]) => !text.endsWith('/udp') || !found.has(text.slice(0, -4)))
		.map(([text, open]) => ({text, open}))
}
