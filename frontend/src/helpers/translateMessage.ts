interface Pattern {
	expression: RegExp
	/** How much of the text is fixed: the most precise pattern goes first. */
	weight: number
	translation: string
}

/** Longer ones are not from boxray, and take long to match. */
const MAX_LENGTH = 500

/**
 * Makes a translator for the texts that boxray writes in English in a result. Its keys
 * are those of the Go code, with %s and %d for what changes, and {0}, {1}... for the same
 * in a translation. What is not known stays in English.
 */
export function createTranslator(messages: Record<string, string>) {
	const patterns = Object.entries(messages).map(([key, translation]): Pattern => ({
		expression: new RegExp(`^${key.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replaceAll('%s', '(.+?)').replaceAll('%d', '(\\d+)')}$`),
		weight: key.replace(/%[sd]/g, '').length,
		translation,
	})).sort((a, b) => b.weight - a.weight)

	return function translate(text: string): string {
		if (text.length > MAX_LENGTH) {
			return text
		}
		for (const {expression, translation} of patterns) {
			const match = expression.exec(text)
			if (match) {
				// A name has no space, so what has one is a text inside the text.
				const values = match.slice(1).map(value => value.includes(' ') ? translate(value) : value)
				return translation.replace(/\{(\d)\}/g, (_, i) => values[Number(i)] ?? '')
			}
		}
		return text
	}
}
