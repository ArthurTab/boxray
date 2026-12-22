import type {ScanNode} from '@/client/scan'
import {LOGOS, SIGNS} from '@/constants/logos'

export interface Icon {
	path: string
	color: string
}

/** The logo of what a node runs, or the sign of its kind. */
export function getIcon(node: ScanNode): Icon {
	// "ghcr.io/acme/web:1.4" is "web"
	const image = node.attributes.image?.replace(/[:@][^/]*$/, '').split('/').at(-1)
	const name = (image ?? node.name).toLowerCase()
	const logo = LOGOS.find(([pattern]) => pattern.test(name))?.[1]
	return logo ? {path: logo.path, color: `#${logo.hex}`} : {path: getSign(node), color: '#5b6472'}
}

function getSign(node: ScanNode): string {
	if (node.attributes.datastore) {
		return SIGNS.datastore
	}
	return node.kind === 'container' ? SIGNS.container : node.kind === 'external' ? SIGNS.external : SIGNS.program
}
