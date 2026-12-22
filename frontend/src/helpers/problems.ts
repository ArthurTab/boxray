import type {Scan, ScanNode} from '@/client/scan'

export type Trouble = 'failed' | 'restarting' | 'dead'

export interface Problem {
	serious: boolean
	node?: ScanNode
	/** A key of `problems` in the translations, or the text that boxray wrote. */
	key?: Trouble | 'notElevated' | 'collectorFailed'
	text?: string
	collector?: string
}

const TROUBLES: Record<string, Trouble> = {
	'failed': 'failed',
	'auto-restart': 'restarting',
	'restarting': 'restarting',
	'dead': 'dead',
}

/** What is wrong with a node, if anything. */
export function getTrouble(node: ScanNode): Trouble | undefined {
	// "dead" is the normal state of a unit that is stopped.
	if (node.state === 'dead' && node.kind !== 'container') {
		return undefined
	}
	return TROUBLES[node.state ?? '']
}

/** All there is to know, the serious first. */
export function getProblems(scan: Scan): Problem[] {
	const problems: Problem[] = []
	for (const node of scan.nodes.values()) {
		const key = getTrouble(node)
		if (key) {
			problems.push({serious: true, node, key})
		}
	}
	if (scan.scan.elevated === false) {
		problems.push({serious: true, key: 'notElevated'})
	}
	for (const {name, status} of scan.collectors) {
		if (status === 'failed') {
			problems.push({serious: true, key: 'collectorFailed', collector: name})
		}
	}
	for (const {level, message, collector} of scan.diagnostics) {
		problems.push({serious: level !== 'info', text: message, collector})
	}
	return problems.sort((a, b) => Number(b.serious) - Number(a.serious))
}
