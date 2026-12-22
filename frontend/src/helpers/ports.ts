import type {ScanNode} from '@/client/scan'

/** Who can reach a port, as far as is known, from the fewest to the most. */
const ACCESSES = ['local', 'limited', 'open'] as const

export type Access = typeof ACCESSES[number]

export interface Port {
	text: string
	access: Access
}

export function isLocal(address: string): boolean {
	const plain = address.replace(/^::ffff:/i, '')
	return plain === '::1' || plain.startsWith('127.')
}

/** "limited" is for some machines only: those of a VPN, or those that the firewall lets in. */
function getAccess({address, reach, firewall}: ScanNode['listens'][number]): Access {
	if (isLocal(address) || reach === 'loopback' || firewall === 'blocked') {
		return 'local'
	}
	return reach === 'vpn' || firewall === 'limited' ? 'limited' : 'open'
}

/** Is a site only for a VPN? "private" is not enough: hosting providers often lead a public address to one. */
export function isPrivate({attributes}: ScanNode): boolean {
	return attributes.reach === 'vpn'
}

/** The ports of a node, once each: "::" and "0.0.0.0" are the same to a reader. */
export function getPorts(node: ScanNode): Port[] {
	const found = new Map<string, Access>()
	for (const listen of node.listens.toSorted((a, b) => a.port - b.port)) {
		const {port, protocol} = listen
		const text = protocol === 'tcp' ? String(port) : `${port}/${protocol}`
		const access = getAccess(listen)
		const before = found.get(text) ?? 'local'
		found.set(text, ACCESSES.indexOf(access) > ACCESSES.indexOf(before) ? access : before)
	}
	return [...found]
		// 443/udp next to 443 is only HTTP/3.
		.filter(([text]) => !text.endsWith('/udp') || !found.has(text.slice(0, -4)))
		.map(([text, access]) => ({text, access}))
}
