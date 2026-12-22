import {computed, onBeforeUnmount, onMounted, ref, type Ref} from 'vue'

import type {Box} from '@/helpers/diagram/placeDiagram'

const MIN_ZOOM = 0.15
const MAX_ZOOM = 2
const MARGIN = 24
const DRAG_DISTANCE = 4

/** Moves a sheet inside a frame: drag or scroll to move, pinch to zoom. */
export function usePanZoom(frame: Ref<HTMLElement | null>, size: Ref<{width: number, height: number} | undefined>) {
	const view = ref({x: 0, y: 0, zoom: 1})
	const transform = computed(() => `translate(${view.value.x}px, ${view.value.y}px) scale(${view.value.zoom})`)

	function fit() {
		if (!frame.value || !size.value) {
			return
		}
		const {clientWidth, clientHeight} = frame.value
		const {width, height} = size.value
		// On a small screen, a readable part is better than all of it in tiny letters.
		const zoom = Math.max(0.55, Math.min(1.15, (clientWidth - 2 * MARGIN) / width, (clientHeight - 2 * MARGIN) / height))
		view.value = {
			zoom,
			x: Math.max(MARGIN, (clientWidth - width * zoom) / 2),
			y: Math.max(MARGIN, (clientHeight - height * zoom) / 2),
		}
	}

	/** Zooms around a point of the frame, its middle by default. */
	function zoomBy(factor: number, x = frame.value!.clientWidth / 2, y = frame.value!.clientHeight / 2) {
		const before = view.value
		const zoom = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, before.zoom * factor))
		const ratio = zoom / before.zoom
		view.value = {zoom, x: x - (x - before.x) * ratio, y: y - (y - before.y) * ratio}
	}

	function onWheel(event: WheelEvent) {
		if (event.ctrlKey || event.metaKey) { // also what a pinch on a trackpad sends
			const {left, top} = frame.value!.getBoundingClientRect()
			zoomBy(Math.exp(-event.deltaY * 0.01), event.clientX - left, event.clientY - top)
			return
		}
		view.value = {...view.value, x: view.value.x - event.deltaX, y: view.value.y - event.deltaY}
	}

	let dragged = false

	function onPointerDown(down: PointerEvent) {
		if (down.button !== 0) {
			return
		}
		dragged = false
		const start = view.value
		const listeners = new AbortController()
		const {signal} = listeners
		addEventListener('pointermove', event => {
			const x = event.clientX - down.clientX
			const y = event.clientY - down.clientY
			dragged ||= Math.hypot(x, y) > DRAG_DISTANCE
			if (dragged) {
				view.value = {...start, x: start.x + x, y: start.y + y}
			}
		}, {signal})
		addEventListener('pointerup', () => listeners.abort(), {signal})
		addEventListener('pointercancel', () => listeners.abort(), {signal})
	}

	/** The click that ends a drag must do nothing. */
	function onClick(event: MouseEvent) {
		if (dragged && event.detail > 0) { // 0 comes from a keyboard
			event.preventDefault()
			event.stopPropagation()
		}
		dragged = false
	}

	/** Brings a box into sight, for those who move with a keyboard. */
	function reveal(box: Box) {
		const {x, y, zoom} = view.value
		const {clientWidth, clientHeight} = frame.value!
		frame.value!.scrollTo(0, 0) // where the browser went by itself
		const left = x + box.x * zoom
		const top = y + box.y * zoom
		if (left < 0 || top < 0 || left + box.width * zoom > clientWidth || top + box.height * zoom > clientHeight) {
			view.value = {
				zoom,
				x: clientWidth / 2 - (box.x + box.width / 2) * zoom,
				y: clientHeight / 2 - (box.y + box.height / 2) * zoom,
			}
		}
	}

	const observer = new ResizeObserver(fit)
	onMounted(() => observer.observe(frame.value!))
	onBeforeUnmount(() => observer.disconnect())

	return {transform, fit, zoomBy, reveal, onWheel, onPointerDown, onClick}
}
