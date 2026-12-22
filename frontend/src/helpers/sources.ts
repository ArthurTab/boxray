import type {Scan} from '@/client/scan'
import {getToolName} from '@/helpers/names'

/** Someone who can reach a thing that is not open to everyone. A key of `access.sources`. */
export type Source =
	| {kind: 'vpn', tool: string, name: string}
	| {kind: 'network' | 'address', name: string}

/** Ranges that the Internet does not carry: one has to be there, or come through a VPN. */
const PRIVATE = /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.|169\.254\.|f[cd][0-9a-f]{2}:|fe80:)/i

/** Reads `limited_to`: interfaces of VPNs, whatever they are, IPs and CIDRs. */
export function getSources(scan: Scan, limitedTo: readonly string[]): Source[] {
	return limitedTo.map(name => {
		const vpn = scan.nodes.get(`vpn:${name}`)
		if (vpn) {
			return {kind: 'vpn', tool: getToolName(vpn), name}
		}
		return {kind: PRIVATE.test(name) ? 'network' : 'address', name}
	})
}
