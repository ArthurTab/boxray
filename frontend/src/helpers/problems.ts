import type {Scan, ScanNode} from '@/client/scan'

export type Trouble = 'failed' | 'restarting' | 'dead' | 'unhealthy'

export interface Problem {
	serious: boolean
	node?: ScanNode
	/** A key of `problems` in the translations, or the text that boxray wrote. */
	key?: 'notElevated' | 'collectorFailed' | 'olderResult'
	text?: string
	/** What to do about it, as boxray wrote it. */
	fix?: string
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
	return TROUBLES[node.state ?? ''] ?? (node.attributes.health === 'unhealthy' && node.state === 'running' ? 'unhealthy' : undefined)
}

/**
 * A unit that did its work and ended, such as one that sets up a network, is "exited"
 * and still active. A container that exited is stopped.
 */
const ACTIVE_UNITS = ['running', 'exited', 'listening', 'waiting']

/** Does what it is meant to do, as far as is known. */
export function isActive({kind, state}: ScanNode): boolean {
	return state === undefined || state === 'running' || (kind === 'unit' && ACTIVE_UNITS.includes(state))
}

/** What boxray found wrong, and what the scan could not see. The serious first. */
export function getProblems(scan: Scan): Problem[] {
	const problems: Problem[] = (scan.problems ?? []).map(({level, node, message, fix}) => ({
		serious: level !== 'info',
		node: node === undefined ? undefined : scan.nodes.get(node),
		text: message,
		fix,
	}))
	if (!scan.problems) {
		problems.push({serious: false, key: 'olderResult'})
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
