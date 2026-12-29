import type {Scan, ScanEdge, ScanNode} from '@/client/scan'

export type ScanErrorCode = 'notJson' | 'notScan' | 'version' | 'tooLarge'

/** Its code is a key of `import.errors` in the translations. */
export class ScanError extends Error {
	constructor(readonly code: ScanErrorCode, readonly version = '') {
		super(code)
	}
}

// eslint-disable-next-line @typescript-eslint/no-explicit-any -- the file may hold anything
const objects = (value: unknown): any[] => Array.isArray(value) ? value.filter(v => v && typeof v === 'object') : []

// boxray leaves out what is empty.
export const readNode = (node: ScanNode): ScanNode => ({...node, name: String(node.name), listens: objects(node.listens), attributes: node.attributes ?? {}})
export const readEdge = (edge: ScanEdge): ScanEdge => ({...edge, domains: edge.domains ?? [], evidence: objects(edge.evidence)})

/** Finds the links of each node. */
export function indexScan(nodes: Map<string, ScanNode>, all: ScanEdge[]): Pick<Scan, 'nodes' | 'edges' | 'out' | 'in'> {
	const edges = all.filter(edge => nodes.has(edge.from) && nodes.has(edge.to))
	return {
		nodes,
		edges,
		out: Map.groupBy(edges, edge => edge.from),
		in: Map.groupBy(edges, edge => edge.to),
	}
}

/** Reads the text of a result. Any file can be dropped on the page, so nothing is taken for granted. */
export function parseScan(text: string): Scan {
	let raw
	try {
		raw = JSON.parse(text)
	} catch {
		throw new ScanError('notJson')
	}
	const version = raw?.schema_version
	if (typeof version !== 'string' || !Array.isArray(raw.nodes)) {
		throw new ScanError('notScan')
	}
	if (!version.startsWith('1.')) {
		throw new ScanError('version', version)
	}

	const nodes = new Map<string, ScanNode>(objects(raw.nodes).map(node => [node.id, readNode(node)]))

	return {
		host: raw.host ?? {},
		scan: raw.scan ?? {},
		...indexScan(nodes, objects(raw.edges).map(readEdge)),
		firewalls: objects(raw.firewalls).map(firewall => ({...firewall, rules: objects(firewall.rules)})),
		problems: Array.isArray(raw.problems) ? objects(raw.problems) : undefined,
		collectors: objects(raw.collectors),
		diagnostics: objects(raw.diagnostics),
	}
}
