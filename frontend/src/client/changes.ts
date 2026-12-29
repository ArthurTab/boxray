import type {ScanEdge, ScanNode, ScanProblem} from './scan'
import {fetchFromMachines} from './machines'

/** What changed between two scans, as internal/diff describes it. */
export interface Changes {
	added: ScanNode[]
	removed: ScanNode[]
	changed: Change[]
	links_added: ScanEdge[]
	links_removed: ScanEdge[]
	/** Null when one of the scans did not look for problems. */
	found: ScanProblem[] | null
	solved: ScanProblem[] | null
	/** Why a difference may come from the scans and not from the machine. */
	doubts: {code: string, collectors?: string[]}[]
}

export interface Change {
	node: ScanNode
	fields: ChangedField[]
}

export interface ChangedField {
	/** "state", "port", "leads_to", "incoming" or the name of an attribute. */
	name: string
	port?: string
	from: string
	to: string
}

export async function fetchChanges(machine: string, scan: string, since: string): Promise<Changes> {
	return (await fetchFromMachines(`${machine}/scans/${scan}/since/${since}`)).json()
}
