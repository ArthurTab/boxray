import type {Diagram} from './buildDiagram'

/** What the reader points at: a card, or one site of it. */
export interface Target {
	id: string
	site?: string
}

export interface Highlight {
	cards: Set<string>
	lines: Set<string>
}

/** All that requests to the target go through, and for a card also who sends them. */
export function getHighlight(diagram: Diagram, {id, site}: Target): Highlight {
	const cards = new Set([id])
	const lines = new Set<string>()
	const queue = [id]
	for (let current = queue.shift(); current !== undefined; current = queue.shift()) {
		for (const line of diagram.lines) {
			if (line.from !== current || (current === id && site && line.site !== site)) {
				continue
			}
			lines.add(line.id)
			if (!cards.has(line.to)) {
				cards.add(line.to)
				queue.push(line.to)
			}
		}
	}
	for (const line of site ? [] : diagram.lines.filter(line => line.to === id)) {
		lines.add(line.id)
		cards.add(line.from)
	}
	return {cards, lines}
}
