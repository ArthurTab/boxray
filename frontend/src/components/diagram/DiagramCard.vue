<template>
	<!-- The sizes must agree with helpers/diagram/placeDiagram.ts. -->
	<Card
		class="gap-0 border-[1.5px] py-0 shadow-xs"
		:class="{'border-destructive': card.trouble || card.wrong.has(card.node.id), 'border-dashed': card.idle || mark === 'removed', 'border-added': mark === 'added'}"
	>
		<span
			v-if="mark"
			class="pointer-events-none absolute start-2 -top-2.5 rounded-full border border-current bg-card px-1.5 text-xs leading-4 font-semibold"
			:class="MARK_STYLES[mark]"
		>{{ $t(`changes.marks.${mark}`) }}</span>
		<button
			type="button"
			class="flex h-[53px] w-full shrink-0 items-center gap-2.5 rounded-xl ps-2 pe-3 text-start hover:bg-accent"
			:title="`${getKindLabel(card.node.kind)} ${card.node.name}`"
			v-bind="pointing()"
			@click="$emit('select', card.node.id)"
		>
			<NodeIcon :node="card.node" />
			<TriangleAlert
				v-if="card.wrong.has(card.node.id) && !card.trouble"
				role="img"
				class="absolute -end-2 -top-2 size-5 fill-card text-destructive"
				:aria-label="$t('problems.toSee')"
			>
				<title>{{ $t('problems.toSee') }}</title>
			</TriangleAlert>
			<span class="grid min-w-0 leading-tight">
				<span
					data-slot="diagram-card-title"
					class="truncate text-[15px] font-semibold"
					:class="{'line-through': mark === 'removed'}"
				>{{ card.title }}</span>
				<span
					v-if="card.trouble"
					class="text-[13px] font-semibold whitespace-nowrap text-destructive"
				>{{ $t(`diagram.trouble.${card.trouble}`) }}</span>
				<span
					v-else-if="card.idle"
					class="truncate text-[13px] text-muted-foreground"
				>{{ card.node.state && getStateLabel(card.node.kind, card.node.state) }}</span>
				<span
					v-else-if="card.note"
					class="truncate text-[13px] text-muted-foreground"
				>{{ card.note }}</span>
				<span
					v-else-if="card.ports.length > 0"
					class="flex gap-2 text-[13px] whitespace-nowrap text-muted-foreground"
				>
					<span
						v-for="port in card.ports.slice(0, MAX_PORTS)"
						:key="port.text"
						:class="PORT_STYLES[port.access]"
						:title="$t(`diagram.ports.${port.access}`)"
					>{{ port.text }}</span>
					<span v-if="card.ports.length > MAX_PORTS">+{{ card.ports.length - MAX_PORTS }}</span>
				</span>
			</span>
		</button>
		<ul
			v-if="card.sites.length > 0"
			class="border-t px-1"
		>
			<li
				v-for="site in card.sites"
				:key="site.id"
				class="h-[30px] py-px"
			>
				<button
					type="button"
					class="flex size-full items-center justify-end gap-1.5 rounded-md px-2 text-[13px] hover:bg-accent data-lit:bg-accent"
					:data-lit="litSites?.has(site.id) || undefined"
					v-bind="pointing(site.id)"
					@click="$emit('select', site.id)"
				>
					<LockKeyhole
						v-if="isLimited(site)"
						role="img"
						class="size-3 shrink-0 text-muted-foreground"
						:aria-label="$t('diagram.limitedSite')"
					>
						<title>{{ $t('diagram.limitedSite') }}</title>
					</LockKeyhole>
					<span
						v-if="card.marks.has(site.id)"
						role="img"
						class="font-semibold"
						:class="MARK_STYLES[card.marks.get(site.id)!]"
						:aria-label="$t(`changes.marks.${card.marks.get(site.id)}`)"
					>{{ MARK_SIGNS[card.marks.get(site.id)!] }}</span>
					<span
						class="truncate"
						:class="{
							'underline decoration-destructive decoration-wavy': card.wrong.has(site.id),
							'line-through': card.marks.get(site.id) === 'removed',
						}"
						:title="card.wrong.has(site.id) ? $t('problems.toSee') : undefined"
					>{{ site.name }}</span>
				</button>
			</li>
		</ul>
	</Card>
</template>

<script setup lang="ts">
import {LockKeyhole, TriangleAlert} from '@lucide/vue'
import {computed} from 'vue'

import {Card} from '@/components/ui/card'
import {useLabels} from '@/composables/useLabels'
import type {DiagramCard} from '@/helpers/diagram/buildDiagram'
import type {Target} from '@/helpers/diagram/getHighlight'
import {MARK_SIGNS, MARK_STYLES} from '@/constants/marks'
import {PORT_STYLES} from '@/constants/portStyles'
import {isLimited} from '@/helpers/ports'
import {MAX_PORTS} from '@/helpers/diagram/placeDiagram'

import NodeIcon from './NodeIcon.vue'

const props = defineProps<{
	card: DiagramCard
	/** The rows to point out. */
	litSites?: Set<string>
}>()

const emit = defineEmits<{
	select: [id: string]
	point: [target?: Target]
	/** The keyboard came here. */
	reach: []
}>()

const {getKindLabel, getStateLabel} = useLabels()

const mark = computed(() => props.card.marks.get(props.card.node.id))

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
