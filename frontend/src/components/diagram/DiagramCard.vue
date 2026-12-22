<template>
	<article
		class="card"
		:class="{'is-broken': card.trouble, 'is-idle': card.idle}"
	>
		<button
			type="button"
			class="main"
			:title="`${getKindLabel(card.node.kind)} ${card.node.name}`"
			v-bind="pointing()"
			@click="$emit('select', card.node.id)"
		>
			<NodeIcon :node="card.node" />
			<span class="texts">
				<span class="title">{{ card.title }}</span>
				<span
					v-if="card.trouble"
					class="small trouble"
				>{{ $t(`diagram.trouble.${card.trouble}`) }}</span>
				<span
					v-else-if="card.idle"
					class="small"
				>{{ card.node.state }}</span>
				<span
					v-else-if="card.ports.length > 0"
					class="small"
				>
					<span
						v-for="port in card.ports.slice(0, MAX_PORTS)"
						:key="port.text"
						:class="{'is-open-port': port.open}"
						:title="port.open ? $t('diagram.openPort') : $t('diagram.localPort')"
					>{{ port.text }}</span>
					<span v-if="card.ports.length > MAX_PORTS">+{{ card.ports.length - MAX_PORTS }}</span>
				</span>
			</span>
		</button>
		<ul v-if="card.sites.length > 0">
			<li
				v-for="site in card.sites"
				:key="site.id"
			>
				<button
					type="button"
					class="site"
					v-bind="pointing(site.id)"
					@click="$emit('select', site.id)"
				>
					{{ site.name }}
				</button>
			</li>
		</ul>
	</article>
</template>

<script setup lang="ts">
import {useLabels} from '@/composables/useLabels'
import type {DiagramCard} from '@/helpers/diagram/buildDiagram'
import type {Target} from '@/helpers/diagram/getHighlight'
import {MAX_PORTS} from '@/helpers/diagram/placeDiagram'

import NodeIcon from './NodeIcon.vue'

const props = defineProps<{card: DiagramCard}>()

const emit = defineEmits<{
	select: [id: string]
	point: [target?: Target]
	/** The keyboard came here. */
	reach: []
}>()

const {getKindLabel} = useLabels()

/** A mouse and a keyboard both point at a card or at one of its sites. */
function pointing(site?: string) {
	const point = () => emit('point', {id: props.card.node.id, site})
	const leave = () => emit('point')
	return {
		onMouseenter: point,
		onMouseleave: leave,
		onBlur: leave,
		onFocus(event: FocusEvent) {
			point()
			if ((event.currentTarget as HTMLElement).matches(':focus-visible')) {
				emit('reach')
			}
		},
	}
}
</script>

<style scoped>
/* The heights must agree with helpers/diagram/placeDiagram.ts. */
.card {
	display: flex;
	flex-direction: column;
	border: 1.5px solid var(--border);
	border-radius: 12px;
	background: var(--surface);
}

.is-idle {
	border-style: dashed;
}

.is-broken {
	border-color: var(--danger);
}

.main,
.site {
	inline-size: 100%;
	border: 0;
	background: none;

	&:hover {
		background: var(--hover);
	}
}

.main {
	display: flex;
	flex: none;
	align-items: center;
	gap: 10px;
	block-size: 53px;
	padding-inline: 9px 12px;
	border-radius: 11px;
	text-align: start;
}

.texts {
	display: grid;
	min-inline-size: 0;
	line-height: 1.3;
}

.title {
	overflow: hidden;
	font-size: 15px;
	font-weight: 600;
	text-overflow: ellipsis;
	white-space: nowrap;
}

.small {
	display: flex;
	gap: 8px;
	color: var(--text-light);
	font-size: 13px;
	white-space: nowrap;
}

.trouble {
	color: var(--danger);
	font-weight: 600;
}

ul {
	padding-inline: 4px;
	border-block-start: 1px solid var(--border);
}

.site {
	overflow: hidden;
	block-size: 28px;
	margin-block: 1px;
	padding-inline: 9px;
	border-radius: 7px;
	font-size: 13px;
	text-align: end;
	text-overflow: ellipsis;
	white-space: nowrap;
}
</style>
