import ELK, {type ElkNode, type ElkPort} from 'elkjs/lib/elk.bundled.js'

import {isLimited} from '@/helpers/ports'

import {SERVICES, type Diagram, type DiagramCard} from './buildDiagram'
import {getRoundedPath} from './getRoundedPath'

export interface Box {
	x: number
	y: number
	width: number
	height: number
}

export interface PlacedDiagram {
	width: number
	height: number
	/** Of cards and frames, by ID. */
	boxes: Map<string, Box>
	/** Of lines, as the `d` of an SVG path. */
	paths: Map<string, string>
}

/** Gives the width of a text, in pixels. */
export type Measure = (text: string, font: 'title' | 'small') => number

// The styles of DiagramCard.vue must agree with these.
const HEAD_HEIGHT = 56
const ROW_HEIGHT = 30
const MIN_WIDTH = 132
const MAX_WIDTH = 340

export const MAX_PORTS = 3

const LAYOUT = {
	'elk.algorithm': 'layered',
	'elk.direction': 'RIGHT',
	'elk.hierarchyHandling': 'INCLUDE_CHILDREN',
	'elk.edgeRouting': 'ORTHOGONAL',
	'elk.json.edgeCoords': 'ROOT',
	'elk.json.shapeCoords': 'ROOT',
	'elk.padding': '[top=8,left=8,bottom=8,right=8]',
	'elk.spacing.nodeNode': '22',
	'elk.spacing.componentComponent': '32',
	'elk.spacing.edgeNode': '18',
	'elk.spacing.edgeEdge': '10',
	'elk.layered.spacing.nodeNodeBetweenLayers': '56',
	'elk.layered.spacing.edgeNodeBetweenLayers': '20',
	'elk.layered.spacing.edgeEdgeBetweenLayers': '10',
	'elk.layered.nodePlacement.strategy': 'NETWORK_SIMPLEX',
	'elk.layered.thoroughness': '20',
}

/** Finds a place for everything, with few crossings and lines around the cards. */
export async function placeDiagram(diagram: Diagram, measure: Measure): Promise<PlacedDiagram> {
	const cards = [...diagram.cards.values()]
	const widths = new Map(cards.map(card => [card, getWidth(card, measure)]))
	// The services make a list, which reads better aligned.
	const services = cards.filter(card => card.group === SERVICES)
	const widest = Math.max(...services.map(card => widths.get(card)!))
	services.forEach(card => widths.set(card, widest))

	const inGroup = (id: string) => cards.filter(card => card.group === id).map(card => toElk(card, widths.get(card)!))
	const graph: ElkNode = {
		id: 'root',
		layoutOptions: LAYOUT,
		children: [
			...inGroup(''),
			...diagram.groups.map(({id}) => ({
				id,
				layoutOptions: {'elk.padding': '[top=46,left=18,bottom=18,right=18]'},
				children: inGroup(id),
			})),
		],
		edges: diagram.lines.map(({id, from, site, to}) => ({
			id,
			sources: [site ? `site ${site}` : `out ${from}`],
			targets: [`in ${to}`],
		})),
	}
	const root = await new ELK().layout(graph)

	const boxes = new Map<string, Box>()
	const paths = new Map<string, string>()
	const collect = (node: ElkNode) => {
		for (const {id, sections} of node.edges ?? []) {
			for (const {startPoint, bendPoints = [], endPoint} of sections ?? []) {
				paths.set(id, getRoundedPath([startPoint, ...bendPoints, endPoint]))
			}
		}
		for (const child of node.children ?? []) {
			const {id, x = 0, y = 0, width = 0, height = 0} = child
			boxes.set(id, {x, y, width, height})
			collect(child)
		}
	}
	collect(root)
	return {width: root.width ?? 0, height: root.height ?? 0, boxes, paths}
}

function getWidth({title, note, ports, sites, marks}: DiagramCard, measure: Measure): number {
	const portTexts = ports.slice(0, MAX_PORTS).map(port => port.text)
	const needed = Math.max(
		measure(title, 'title') + 76,
		measure(note ?? '', 'small') + 76,
		measure(portTexts.join('  '), 'small') + (ports.length > MAX_PORTS ? 108 : 78),
		...sites.map(site => measure(site.name, 'small') + (isLimited(site) ? 52 : 34) + (marks.has(site.id) ? 14 : 0)),
	)
	return Math.ceil(Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, needed)))
}

function toElk({node, sites}: DiagramCard, width: number): ElkNode {
	const port = (id: string, side: 'WEST' | 'EAST', y: number): ElkPort => ({
		id,
		x: side === 'WEST' ? 0 : width,
		y,
		width: 0,
		height: 0,
		layoutOptions: {'elk.port.side': side},
	})
	return {
		id: node.id,
		width,
		height: HEAD_HEIGHT + (sites.length > 0 ? sites.length * ROW_HEIGHT + 8 : 0),
		layoutOptions: {'elk.portConstraints': 'FIXED_POS'},
		ports: [
			port(`in ${node.id}`, 'WEST', HEAD_HEIGHT / 2),
			port(`out ${node.id}`, 'EAST', HEAD_HEIGHT / 2),
			...sites.map((site, i) => port(`site ${site.id}`, 'EAST', HEAD_HEIGHT + (i + 0.5) * ROW_HEIGHT)),
		],
	}
}
