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

	const nodes = new Map<string, ScanNode>()
	for (const node of objects(raw.nodes)) {
		nodes.set(node.id, {...node, name: String(node.name), listens: objects(node.listens), attributes: node.attributes ?? {}})
	}
	const edges: ScanEdge[] = objects(raw.edges)
		.filter(edge => nodes.has(edge.from) && nodes.has(edge.to))
		.map(edge => ({...edge, domains: edge.domains ?? [], evidence: objects(edge.evidence)}))

	return {
		host: raw.host ?? {},
		scan: raw.scan ?? {},
		nodes,
		edges,
		out: Map.groupBy(edges, edge => edge.from),
		in: Map.groupBy(edges, edge => edge.to),
		firewalls: objects(raw.firewalls).map(firewall => ({...firewall, rules: objects(firewall.rules)})),
		problems: Array.isArray(raw.problems) ? objects(raw.problems) : undefined,
		collectors: objects(raw.collectors),
		diagnostics: objects(raw.diagnostics),
	}
}
