import type {Changes} from '@/client/changes'
import type {Scan} from '@/client/scan'

import {indexScan, readEdge, readNode} from './parseScan'

export type Mark = 'added' | 'removed' | 'changed'

/** By ID, of nodes and links. */
export type Marks = Map<string, Mark>

/** Puts what is gone back into a scan, so that it can be drawn and read like the rest. */
export function mergeChanges(scan: Scan, changes: Changes): Scan {
	const nodes = new Map([...scan.nodes, ...changes.removed.map(node => [node.id, readNode(node)] as const)])
	return {...scan, ...indexScan(nodes, [...scan.edges, ...changes.links_removed.map(readEdge)])}
}

export function getMarks({added, removed, changed, links_added: linksAdded, links_removed: linksRemoved}: Changes): Marks {
	const mark = (items: {id: string}[], kind: Mark) => items.map(({id}) => [id, kind] as const)
	return new Map([
		...mark(changed.map(({node}) => node).filter(({id}) => id), 'changed'),
		...mark([...added, ...linksAdded], 'added'),
		...mark([...removed, ...linksRemoved], 'removed'),
	])
}

/** Links between things that are in both scans: the others go without saying. */
export function getOwnLinks({added, removed, links_added: linksAdded, links_removed: linksRemoved}: Changes) {
	const ends = new Set([...added, ...removed].map(({id}) => id))
	return [
		...linksAdded.map(edge => ({edge, mark: 'added' as const})),
		...linksRemoved.map(edge => ({edge, mark: 'removed' as const})),
	].filter(({edge}) => !ends.has(edge.from) && !ends.has(edge.to))
}

export function countChanges(changes: Changes): number {
	return changes.added.length + changes.removed.length + changes.changed.length + getOwnLinks(changes).length
		+ (changes.found?.length ?? 0) + (changes.solved?.length ?? 0)
}
