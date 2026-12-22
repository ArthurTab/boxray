import type {Scan, ScanEdge, ScanNode} from '@/client/scan'
import {getProjectTitle, getTitle} from '@/helpers/names'
import {getPorts, type Port} from '@/helpers/ports'
import {getTrouble, type Trouble} from '@/helpers/problems'

export interface DiagramCard {
	node: ScanNode
	title: string
	/** ID of its frame, "" for none. */
	group: string
	/** The domains of a proxy, one row each. */
	sites: ScanNode[]
	ports: Port[]
	trouble?: Trouble
	idle: boolean
}

export interface DiagramLine {
	id: string
	from: string
	/** The row it starts from. */
	site?: string
	to: string
}

export interface DiagramGroup {
	id: string
	/** Absent for the services of the machine, which are not a project. */
	title?: string
}

export interface Diagram {
	groups: DiagramGroup[]
	cards: Map<string, DiagramCard>
	lines: DiagramLine[]
	/** What is left out is listed, never dropped in silence. */
	hidden: ScanNode[]
}

/** The frame of what runs without a container. */
export const SERVICES = 'services'

/** Decides what is drawn: what is linked, with what belongs together in a frame. */
export function buildDiagram(scan: Scan): Diagram {
	const edges = scan.edges.filter(edge => !isMinor(scan, edge))
	const linked = new Set(edges.flatMap(edge => [edge.from, edge.to]))
	const proxies = new Set(edges.filter(edge => edge.kind === 'served_by').map(edge => edge.to))

	const cards = new Map<string, DiagramCard>()
	for (const node of scan.nodes.values()) {
		if (!isShown(scan, node, linked)) {
			continue
		}
		const project = node.parent ? scan.nodes.get(node.parent) : undefined
		const standsAlone = node.kind === 'external' || node.kind === 'container' || proxies.has(node.id)
		const trouble = getTrouble(node)
		cards.set(node.id, {
			node,
			title: getTitle(node, project),
			group: project?.id ?? (standsAlone ? '' : SERVICES),
			sites: getSites(scan, node),
			ports: getPorts(node),
			trouble,
			idle: !trouble && node.state !== undefined && node.state !== 'running',
		})
	}

	const used = new Set([...cards.values()].map(card => card.group).filter(Boolean))
	const isRow = (node: ScanNode) => (scan.out.get(node.id) ?? []).some(edge => edge.kind === 'served_by' && cards.has(edge.to))
	return {
		groups: [...used].map(id => ({id, title: id === SERVICES ? undefined : getProjectTitle(scan.nodes.get(id)!)})),
		cards,
		lines: getLines(edges, cards),
		hidden: [...scan.nodes.values()].filter(node => !cards.has(node.id) && !used.has(node.id) && !isRow(node)),
	}
}

/** Being started by a timer, or having talked to some address, says little. */
function isMinor(scan: Scan, edge: ScanEdge): boolean {
	return edge.kind === 'triggers' || (edge.kind === 'connects_to' && scan.nodes.get(edge.to)?.kind === 'external')
}

function isShown(scan: Scan, node: ScanNode, linked: Set<string>): boolean {
	switch (node.kind) {
		case 'domain': // a row of its proxy
		case 'project': // a frame
		case 'job':
			return false
		case 'container':
		case 'guest':
			return true
	}
	if (linked.has(node.id) || node.listens.length > 0 || getTrouble(node)) {
		return true
	}
	// boxray keeps a unit without any link on purpose. Those with minor ones are noise.
	return node.kind === 'unit' && !scan.out.has(node.id) && !scan.in.has(node.id)
}

/** The domains of a proxy, those that lead to the same place next to each other. */
function getSites(scan: Scan, proxy: ScanNode): ScanNode[] {
	const routes = (scan.out.get(proxy.id) ?? []).filter(edge => edge.kind === 'routes_to')
	const getTargets = (domain: ScanNode) => routes
		.filter(edge => edge.domains.includes(domain.name))
		.map(edge => edge.to)
		.sort()
		.join() || '\uffff' // those that lead nowhere come last
	return (scan.in.get(proxy.id) ?? [])
		.filter(edge => edge.kind === 'served_by')
		.map(edge => scan.nodes.get(edge.from)!)
		.sort((a, b) => getTargets(a).localeCompare(getTargets(b)) || a.name.localeCompare(b.name))
}

/** One line for each pair, however many ways there are to know about it. */
function getLines(edges: ScanEdge[], cards: Map<string, DiagramCard>): DiagramLine[] {
	const lines = new Map<string, DiagramLine>()
	for (const {from, to, kind, domains} of edges) {
		const card = cards.get(from)
		if (!card || !cards.has(to) || from === to) {
			continue
		}
		const rows = kind === 'routes_to' ? card.sites.filter(site => domains.includes(site.name)) : []
		for (const site of rows.length > 0 ? rows : [undefined]) {
			const id = `${from}|${site?.id ?? ''}|${to}`
			lines.set(id, {id, from, site: site?.id, to})
		}
	}
	return [...lines.values()]
}
