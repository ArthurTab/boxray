import type {Scan, ScanEdge, ScanNode} from '@/client/scan'
import type {Mark, Marks} from '@/helpers/mergeChanges'
import {getProjectTitle, getTitle} from '@/helpers/names'
import {getPorts, type Port} from '@/helpers/ports'
import {getProblems, getTrouble, isActive, type Trouble} from '@/helpers/problems'

export interface DiagramCard {
	node: ScanNode
	title: string
	/** A line under the title. */
	note?: string
	/** ID of its frame, "" for none. */
	group: string
	/** The domains of a proxy, one row each. */
	sites: ScanNode[]
	ports: Port[]
	trouble?: Trouble
	/** IDs of itself and its sites, when something serious is wrong with them. */
	wrong: Set<string>
	/** What changed in itself and its sites, by ID. */
	marks: Marks
	idle: boolean
}

export interface DiagramLine {
	id: string
	from: string
	/** The row it starts from. */
	site?: string
	to: string
	/** The rows that it is about, when it is not the whole card. */
	toSites?: string[]
	/** Only when it is that of all the links that it stands for. */
	mark?: Mark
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
export function buildDiagram(scan: Scan, marks: Marks = new Map()): Diagram {
	const edges = scan.edges.filter(edge => !isMinor(scan, edge))
	const linked = new Set(edges.flatMap(edge => [edge.from, edge.to]))
	const proxies = new Set(edges.filter(edge => edge.kind === 'served_by').map(edge => edge.to))

	const wrong = new Set(getProblems(scan).filter(({serious}) => serious).map(({node}) => node?.id))

	const cards = new Map<string, DiagramCard>()
	for (const node of scan.nodes.values()) {
		if (!isShown(scan, node, linked)) {
			continue
		}
		const project = node.parent ? scan.nodes.get(node.parent) : undefined
		const standsAlone = ['external', 'container', 'vpn'].includes(node.kind) || proxies.has(node.id)
		const trouble = getTrouble(node)
		const sites = getSites(scan, node)
		cards.set(node.id, {
			node,
			title: getTitle(node, project),
			note: node.kind === 'vpn' ? node.name : node.attributes.ddns && `DDNS (${node.attributes.ddns})`,
			group: project?.id ?? (standsAlone ? '' : SERVICES),
			sites,
			ports: getPorts(node),
			trouble,
			wrong: new Set([node, ...sites].map(({id}) => id).filter(id => wrong.has(id))),
			marks: new Map([node, ...sites].flatMap(({id}) => marks.has(id) ? [[id, marks.get(id)!]] : [])),
			idle: !trouble && !isActive(node),
		})
	}

	const used = new Set([...cards.values()].map(card => card.group).filter(Boolean))
	const isRow = (node: ScanNode) => (scan.out.get(node.id) ?? []).some(edge => edge.kind === 'served_by' && cards.has(edge.to))
	return {
		groups: [...used].map(id => ({id, title: id === SERVICES ? undefined : getProjectTitle(scan.nodes.get(id)!)})),
		cards,
		lines: getLines(scan, edges, cards, marks),
		hidden: [...scan.nodes.values()].filter(node => !cards.has(node.id) && !used.has(node.id) && !isRow(node)),
	}
}

/** Being started by a timer, or having talked to some address, says little. */
function isMinor(scan: Scan, edge: ScanEdge): boolean {
	return edge.kind === 'triggers' || (edge.kind === 'connects_to' && scan.nodes.get(edge.to)?.kind === 'external')
}

function isShown(scan: Scan, node: ScanNode, linked: Set<string>): boolean {
	// Sites depend on it, although nothing links them.
	if (node.attributes.ddns) {
		return true
	}
	switch (node.kind) {
		case 'domain': // a row of its proxy
		case 'project': // a frame
		case 'job':
			return false
		case 'container':
		case 'guest':
		case 'vpn':
			return true
	}
	// What only makes a VPN is the card of that VPN.
	const links = [...scan.out.get(node.id) ?? [], ...scan.in.get(node.id) ?? []]
	if (links.length > 0 && links.every(edge => edge.kind === 'provides') && node.listens.length === 0 && !getTrouble(node)) {
		return false
	}
	if (linked.has(node.id) || node.listens.length > 0 || getTrouble(node)) {
		return true
	}
	// boxray keeps a unit without any link on purpose. Those with minor ones are noise.
	return node.kind === 'unit' && links.length === 0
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
function getLines(scan: Scan, edges: ScanEdge[], cards: Map<string, DiagramCard>, marks: Marks): DiagramLine[] {
	const lines = new Map<string, DiagramLine>()
	const add = (line: DiagramLine, mark?: Mark) => {
		const before = lines.get(line.id)
		lines.set(line.id, {...line, mark: before && before.mark !== mark ? undefined : mark})
	}
	for (const {id: edge, from, to, kind, domains} of edges) {
		const card = cards.get(from)
		if (card && kind === 'gives_access_to' && scan.nodes.get(to)?.kind === 'domain') {
			for (const {to: proxy} of (scan.out.get(to) ?? []).filter(edge => edge.kind === 'served_by' && cards.has(edge.to))) {
				const id = `${from}|sites|${proxy}`
				const line = lines.get(id) ?? {id, from, to: proxy, toSites: []}
				line.toSites!.push(to)
				add(line, marks.get(edge))
			}
			continue
		}
		if (!card || !cards.has(to) || from === to) {
			continue
		}
		const rows = kind === 'routes_to' ? card.sites.filter(site => domains.includes(site.name)) : []
		for (const site of rows.length > 0 ? rows : [undefined]) {
			const id = `${from}|${site?.id ?? ''}|${to}`
			add({id, from, site: site?.id, to}, marks.get(edge))
		}
	}
	return [...lines.values()]
}
