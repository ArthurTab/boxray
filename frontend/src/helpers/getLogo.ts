import type {ScanNode} from '@/client/scan'
import {LOGOS, type Logo} from '@/constants/logos'

/** The logo of what a node runs, if it has one here. */
export function getLogo(node: ScanNode): Logo | undefined {
	// "ghcr.io/acme/web:1.4" is "web"
	const image = node.attributes.image?.replace(/[:@][^/]*$/, '').split('/').at(-1)
	const name = (image ?? (node.kind === 'vpn' ? node.attributes.type : undefined) ?? node.name).toLowerCase()
	return LOGOS.find(([pattern]) => pattern.test(name))?.[1]
}
