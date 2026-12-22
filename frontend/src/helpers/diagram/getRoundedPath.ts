export interface Point {
	x: number
	y: number
}

const RADIUS = 10

/** Draws a line through the points, with soft corners. */
export function getRoundedPath(points: Point[]): string {
	const commands = points.map((point, i) => {
		const before = points[i - 1]
		const after = points[i + 1]
		if (!before) {
			return `M${point.x} ${point.y}`
		}
		if (!after) {
			return `L${point.x} ${point.y}`
		}
		const radius = Math.min(RADIUS, getDistance(before, point) / 2, getDistance(point, after) / 2)
		return `L${move(point, before, radius)} Q${point.x} ${point.y} ${move(point, after, radius)}`
	})
	return commands.join(' ')
}

function getDistance(a: Point, b: Point): number {
	return Math.hypot(b.x - a.x, b.y - a.y)
}

function move(from: Point, to: Point, by: number): string {
	const ratio = by / (getDistance(from, to) || 1)
	return `${from.x + (to.x - from.x) * ratio} ${from.y + (to.y - from.y) * ratio}`
}
