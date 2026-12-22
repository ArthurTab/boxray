import type {Diagram} from './buildDiagram'

/** What the reader points at: a card, or one site of it. */
export interface Target {
	id: string
	site?: string
}

export interface Highlight {
	cards: Set<string>
	lines: Set<string>
	/** The rows that the target is about, when it is not all of them. */
	sites: Set<string>
}

/** All that requests to the target go through, and also who sends them. */
export function getHighlight(diagram: Diagram, {id, site}: Target): Highlight {
	const cards = new Set([id])
	const lines = new Set<string>()
	const sites = new Set(site ? [site] : [])
	const queue = [id]
	for (let current = queue.shift(); current !== undefined; current = queue.shift()) {
		for (const line of diagram.lines) {
			const {sites: rows} = diagram.cards.get(current)!
			const chosen = rows.some(row => sites.has(row.id)) // else the whole card
			if (line.from !== current || (chosen && !sites.has(line.site ?? ''))) {
				continue
			}
			lines.add(line.id)
			line.toSites?.forEach(row => sites.add(row))
			if (!cards.has(line.to)) {
				cards.add(line.to)
				queue.push(line.to)
			}
		}
	}
	for (const line of diagram.lines.filter(line => line.to === id && (!site || line.toSites?.includes(site)))) {
		lines.add(line.id)
		cards.add(line.from)
	}
	return {cards, lines, sites}
}
