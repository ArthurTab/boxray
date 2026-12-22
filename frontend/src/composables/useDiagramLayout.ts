import {ref, shallowRef, watch, type Ref} from 'vue'

import type {Diagram} from '@/helpers/diagram/buildDiagram'
import {placeDiagram, type Measure, type PlacedDiagram} from '@/helpers/diagram/placeDiagram'

const FONTS = {
	title: '600 15px "Instrument Sans Variable", system-ui',
	small: '400 13px "Instrument Sans Variable", system-ui',
}

/** Places a diagram, again each time it changes. */
export function useDiagramLayout(diagram: Ref<Diagram>) {
	const placed = shallowRef<PlacedDiagram>()
	const failed = ref(false)

	watch(diagram, async current => {
		try {
			// Without the font, texts would get the wrong width.
			await document.fonts.load(FONTS.title)
			const result = await placeDiagram(current, createMeasure())
			if (current === diagram.value) { // else another file was opened meanwhile
				placed.value = result
				failed.value = false
			}
		} catch (e) {
			console.error(e)
			failed.value = true
		}
	}, {immediate: true})

	return {placed, failed}
}

function createMeasure(): Measure {
	const context = document.createElement('canvas').getContext('2d')!
	return (text, font) => {
		context.font = FONTS[font]
		return context.measureText(text).width
	}
}
