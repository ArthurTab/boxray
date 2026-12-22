import type {ScanNode} from '@/client/scan'

/** The address of a domain. Text of a scan never becomes a link unless it is a plain host name. */
export function getSiteUrl(node: ScanNode): string | undefined {
	if (node.kind !== 'domain' || !/^[a-z0-9-]+(\.[a-z0-9-]+)+$/i.test(node.name)) {
		return undefined
	}
	return `https://${node.name}/`
}
