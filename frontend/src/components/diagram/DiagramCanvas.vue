<template>
	<main
		ref="frame"
		class="relative min-h-0 flex-1 cursor-grab touch-none overflow-hidden bg-muted/60 bg-[radial-gradient(var(--border)_1px,transparent_1.5px)] bg-size-[22px_22px] select-none active:cursor-grabbing"
		:aria-label="$t('diagram.label')"
		@wheel.prevent="onWheel"
		@pointerdown="onPointerDown"
		@clickCapture="onClick"
	>
		<p
			v-if="failed || diagram.cards.size === 0"
			class="p-8 text-muted-foreground"
		>
			{{ failed ? $t('diagram.failed') : $t('diagram.empty') }}
		</p>
		<div
			v-if="shown"
			class="group/sheet absolute origin-top-left [--group:var(--muted-foreground)]"
			:data-pointing="highlight ? true : undefined"
			:style="{inlineSize: `${shown.placed.width}px`, blockSize: `${shown.placed.height}px`, transform}"
		>
			<section
				v-for="group in shown.diagram.groups"
				:key="group.id"
				class="absolute rounded-2xl border-[1.5px] border-group/45 bg-group/8"
				:style="[getBoxStyle(group.id), getColorStyle(group.id)]"
			>
				<h2 class="px-4.5 py-3 text-[15px] font-semibold text-[color-mix(in_oklab,var(--group)_75%,var(--foreground))]">
					{{ group.title ?? $t('diagram.services') }}
				</h2>
			</section>
			<svg
				class="pointer-events-none absolute inset-0 overflow-visible"
				:width="shown.placed.width"
				:height="shown.placed.height"
				aria-hidden="true"
			>
				<path
					v-for="line in shown.diagram.lines"
					:key="line.id"
					:d="shown.placed.paths.get(line.id)"
					class="fill-none stroke-2 transition-opacity group-data-pointing/sheet:not-data-lit:opacity-10 data-lit:stroke-3"
					:class="[line.mark && MARK_STYLES[line.mark], {'stroke-group': !line.mark, 'stroke-current': line.mark, '[stroke-dasharray:6_5]': line.mark === 'removed'}]"
					:data-lit="highlight?.lines.has(line.id) || undefined"
					:style="getColorStyle(shown.diagram.cards.get(line.to)?.group) ?? getColorStyle(shown.diagram.cards.get(line.from)?.group)"
				/>
			</svg>
			<DiagramCard
				v-for="[id, card] in shown.diagram.cards"
				:key="id"
				class="absolute transition-opacity group-data-pointing/sheet:not-data-lit:opacity-30 data-lit:border-group"
				:data-lit="highlight?.cards.has(id) || undefined"
				:style="[getBoxStyle(id), getColorStyle(card.group)]"
				:card="card"
				:lit-sites="highlight?.sites"
				@point="target = $event"
				@reach="reveal(shown.placed.boxes.get(id)!)"
				@select="$emit('select', $event)"
			/>
		</div>
		<DiagramTools
			class="absolute end-4 bottom-4"
			@pointerdown.stop
			@zoom="zoomBy($event)"
			@fit="fit()"
		/>
	</main>
</template>

<script setup lang="ts">
import {computed, ref, shallowRef, toRef, useTemplateRef, watch} from 'vue'

import {useDiagramLayout} from '@/composables/useDiagramLayout'
import {usePanZoom} from '@/composables/usePanZoom'
import {GROUP_HUES} from '@/constants/colors'
import {MARK_STYLES} from '@/constants/marks'
import {SERVICES, type Diagram} from '@/helpers/diagram/buildDiagram'
import {getHighlight, type Target} from '@/helpers/diagram/getHighlight'
import type {PlacedDiagram} from '@/helpers/diagram/placeDiagram'

import DiagramCard from './DiagramCard.vue'
import DiagramTools from './DiagramTools.vue'

const props = defineProps<{diagram: Diagram}>()

defineEmits<{select: [id: string]}>()

const {placed, failed} = useDiagramLayout(toRef(props, 'diagram'))

// A new diagram only replaces the one on screen once it has its places.
const shown = shallowRef<{diagram: Diagram, placed: PlacedDiagram}>()
watch(placed, value => {
	target.value = undefined
	shown.value = value && {diagram: props.diagram, placed: value}
	fit()
})

const frame = useTemplateRef<HTMLElement>('frame')
const {transform, fit, zoomBy, reveal, onWheel, onPointerDown, onClick} = usePanZoom(frame, placed)

const target = ref<Target>()
const highlight = computed(() => shown.value && target.value && getHighlight(shown.value.diagram, target.value))

const hues = computed(() => new Map(
	shown.value?.diagram.groups
		.filter(group => group.id !== SERVICES)
		.map((group, i) => [group.id, GROUP_HUES[i % GROUP_HUES.length]!]),
))

/** A line has the colour of the frame that it goes to. */
function getColorStyle(group = '') {
	const hue = hues.value.get(group)
	return hue === undefined ? undefined : {'--group': `oklch(var(--group-lightness) 0.13 ${hue})`}
}

function getBoxStyle(id: string) {
	const {x, y, width, height} = shown.value!.placed.boxes.get(id)!
	return {left: `${x}px`, top: `${y}px`, inlineSize: `${width}px`, blockSize: `${height}px`}
}
</script>
