import type {BoxrayScanResult} from './generated/scan'

// An older page meets a newer boxray: kinds that the schema did not have yet are
// possible, whatever the generated types say.
type Open<T, K extends keyof T> = Omit<T, K> & {[P in K]: string}

export type ScanNode = Open<Required<Pick<BoxrayScanResult['nodes'][number], 'listens' | 'attributes'>>
	& Omit<BoxrayScanResult['nodes'][number], 'listens' | 'attributes'>, 'kind'>
export type ScanEdge = Open<Omit<BoxrayScanResult['edges'][number], 'domains'> & {domains: string[]}, 'kind' | 'confidence'>
export type ScanFirewall = NonNullable<BoxrayScanResult['firewalls']>[number]
export type ScanDiagnostic = BoxrayScanResult['diagnostics'][number]
export type ScanProblem = NonNullable<BoxrayScanResult['problems']>[number]
export type ScanCollector = BoxrayScanResult['collectors'][number]

/** A result, with its links indexed. */
export interface Scan {
	host: BoxrayScanResult['host']
	scan: BoxrayScanResult['scan']
	nodes: Map<string, ScanNode>
	edges: ScanEdge[]
	out: Map<string, ScanEdge[]>
	in: Map<string, ScanEdge[]>
	firewalls: ScanFirewall[]
	/** Undefined in a result from before 1.6, which did not look for any. */
	problems?: ScanProblem[]
	collectors: ScanCollector[]
	diagnostics: ScanDiagnostic[]
}

/** Asks boxray ui for its result. There is none when the page is used alone. */
export async function fetchScan(): Promise<string | undefined> {
	try {
		const response = await fetch('api/v1/scan')
		if (response.status === 200 && response.headers.get('Content-Type')?.includes('json')) {
			return await response.text()
		}
	} catch {
		// opened from a disk
	}
	return undefined
}
