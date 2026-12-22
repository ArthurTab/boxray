import type {Scan, ScanNode} from '@/client/scan'

export type Trouble = 'failed' | 'restarting' | 'dead' | 'unhealthy'

export interface Problem {
	serious: boolean
	node?: ScanNode
	/** A key of `problems` in the translations, or the text that boxray wrote. */
	key?: Trouble | 'notElevated' | 'collectorFailed' | 'firewallOff' | 'databaseOpen' | 'certificateExpired' | 'certificateSoon' | 'rootPassword'
	text?: string
	collector?: string
}

/** A database that listens to everyone, where no rule is known to stop them. */
function isOpenDatabase({attributes, listens}: ScanNode): boolean {
	return Boolean(attributes.datastore) && listens.some(({reach, firewall}) =>
		(reach === 'any' || reach === 'public') && firewall !== 'blocked' && firewall !== 'limited')
}

/** Tools renew a certificate when a third of its life is left, which can be days or hours. */
const SOON = 14 * 24 * 3600 * 1000
const SOON_PART = 1 / 6

/** Compares with the time of the scan: the file may be opened much later. */
function getCertificateProblem(scan: Scan, {attributes}: ScanNode): 'certificateExpired' | 'certificateSoon' | undefined {
	const end = Date.parse(attributes.certificate_expires ?? '')
	const left = end - Date.parse(scan.scan.started_at)
	const life = end - Date.parse(attributes.certificate_issued ?? '')
	if (left <= 0) {
		return 'certificateExpired'
	}
	return left < (life > 0 ? Math.min(SOON, life * SOON_PART) : SOON) ? 'certificateSoon' : undefined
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

/** All there is to know, the serious first. */
export function getProblems(scan: Scan): Problem[] {
	const problems: Problem[] = []
	for (const node of scan.nodes.values()) {
		const key = getTrouble(node)
		if (key) {
			problems.push({serious: true, node, key})
		}
		if (isOpenDatabase(node)) {
			problems.push({serious: true, node, key: 'databaseOpen'})
		}
		const certificate = getCertificateProblem(scan, node)
		if (certificate) {
			problems.push({serious: true, node, key: certificate})
		}
		if (node.attributes.root_login === 'yes') {
			problems.push({serious: true, node, key: 'rootPassword'})
		}
	}
	// One that is installed was probably meant to work, unless another took over.
	if (scan.firewalls.length > 0 && !scan.firewalls.some(({active}) => active)) {
		problems.push({serious: true, key: 'firewallOff'})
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
