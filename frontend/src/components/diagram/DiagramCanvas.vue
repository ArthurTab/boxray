<template>
	<main
		ref="frame"
		class="frame"
		:aria-label="$t('diagram.label')"
		@wheel.prevent="onWheel"
		@pointerdown="onPointerDown"
		@clickCapture="onClick"
	>
		<p
			v-if="failed || diagram.cards.size === 0"
			class="message has-text-light"
		>
			{{ failed ? $t('diagram.failed') : $t('diagram.empty') }}
		</p>
		<div
			v-if="shown"
			class="sheet"
			:class="{'is-pointing': highlight}"
			:style="{inlineSize: `${shown.placed.width}px`, blockSize: `${shown.placed.height}px`, transform}"
		>
			<section
				v-for="group in shown.diagram.groups"
				:key="group.id"
				class="group"
				:style="[getBoxStyle(group.id), getColorStyle(group.id)]"
			>
				<h2>{{ group.title ?? $t('diagram.services') }}</h2>
			</section>
			<svg
				:width="shown.placed.width"
				:height="shown.placed.height"
				aria-hidden="true"
			>
				<path
					v-for="line in shown.diagram.lines"
					:key="line.id"
					:d="shown.placed.paths.get(line.id)"
					:class="{'is-lit': highlight?.lines.has(line.id)}"
					:style="getColorStyle(shown.diagram.cards.get(line.to)?.group) ?? getColorStyle(shown.diagram.cards.get(line.from)?.group)"
				/>
			</svg>
			<DiagramCard
				v-for="[id, card] in shown.diagram.cards"
				:key="id"
				class="card"
				:class="{'is-lit': highlight?.cards.has(id)}"
				:style="[getBoxStyle(id), getColorStyle(card.group)]"
				:card="card"
				@point="target = $event"
				@reach="reveal(shown.placed.boxes.get(id)!)"
				@select="$emit('select', $event)"
			/>
		</div>
		<DiagramTools
			class="tools"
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
	return hue === undefined ? undefined : {'--group': `light-dark(oklch(0.55 0.13 ${hue}), oklch(0.72 0.13 ${hue}))`}
}

function getBoxStyle(id: string) {
	const {x, y, width, height} = shown.value!.placed.boxes.get(id)!
	return {left: `${x}px`, top: `${y}px`, inlineSize: `${width}px`, blockSize: `${height}px`}
}
</script>

<style scoped>
.frame {
	position: relative;
	flex: 1;
	overflow: hidden;
	min-block-size: 0;
	background: radial-gradient(var(--dots) 1px, transparent 1.5px) 0 0 / 22px 22px;
	cursor: grab;
	touch-action: none;
	user-select: none;

	&:active {
		cursor: grabbing;
	}
}

.message {
	padding: 2rem;
}

.sheet {
	--group: var(--text-light);

	position: absolute;
	transform-origin: 0 0;
}

svg {
	position: absolute;
	inset: 0;
	overflow: visible;
	pointer-events: none;
}

path {
	fill: none;
	stroke: var(--group);
	stroke-linecap: round;
	stroke-width: 2;
	transition: opacity 0.12s;
}

.group {
	position: absolute;
	border: 1.5px solid color-mix(in oklab, var(--group) 45%, transparent);
	border-radius: 18px;
	background: color-mix(in oklab, var(--group) 8%, var(--background));

	h2 {
		padding: 13px 18px;
		color: color-mix(in oklab, var(--group) 75%, var(--text));
		font-size: 15px;
	}
}

.card {
	position: absolute;
	transition: opacity 0.12s;
}

.is-pointing {
	path:not(.is-lit) {
		opacity: 0.12;
	}

	path.is-lit {
		stroke-width: 3;
	}

	.card:not(.is-lit) {
		opacity: 0.3;
	}

	.card.is-lit {
		border-color: var(--group);
	}
}

.tools {
	position: absolute;
	inset-inline-end: 1rem;
	inset-block-end: 1rem;
}
</style>
