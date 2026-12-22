<template>
	<SidePanel
		v-if="node"
		:title="getShortName(node)"
		@close="$router.push({name: 'home'})"
	>
		<p class="has-text-light kind">
			{{ getKindLabel(node.kind) }}
		</p>
		<p v-if="url">
			<a
				:href="url"
				target="_blank"
				rel="noreferrer noopener"
			>{{ $t('node.open', {url}) }}</a>
		</p>
		<dl v-if="facts.length > 0">
			<div
				v-for="[label, value] in facts"
				:key="label"
			>
				<dt class="has-text-light">
					{{ label }}
				</dt>
				<dd>{{ value }}</dd>
			</div>
		</dl>
		<section
			v-for="group in links"
			:key="group.label"
		>
			<h3>{{ group.label }}</h3>
			<ul>
				<li
					v-for="{edge, other} in group.links"
					:key="edge.id"
				>
					<BaseButton
						variant="text"
						@click="$router.push({name: 'node.details', params: {id: other.id}})"
					>
						{{ getShortName(other) }}
					</BaseButton>
					<p class="has-text-light reason">
						{{ getReason(edge) }}
					</p>
				</li>
			</ul>
		</section>
	</SidePanel>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'

import type {ScanEdge, ScanNode} from '@/client/scan'
import BaseButton from '@/components/base/BaseButton.vue'
import SidePanel from '@/components/misc/SidePanel.vue'
import {useLabels} from '@/composables/useLabels'
import {getSiteUrl} from '@/helpers/getSiteUrl'
import {getShortName} from '@/helpers/names'
import {useScanStore} from '@/stores/scan'

const props = defineProps<{id: string}>()

const {t} = useI18n()
const {getKindLabel, getLinkLabel, getConfidenceLabel, getAttributeLabel} = useLabels()
const scanStore = useScanStore()

const node = computed(() => scanStore.scan?.nodes.get(props.id))
const url = computed(() => node.value && getSiteUrl(node.value))

const facts = computed(() => {
	if (!node.value) {
		return []
	}
	const {state, parent, attributes} = node.value
	const all: [label: string, value: string | undefined][] = [
		[t('node.state'), state],
		[t('node.project'), parent && (scanStore.scan?.nodes.get(parent)?.name ?? parent)],
		[t('node.listens'), getAddresses(node.value)],
		...Object.entries(attributes).map(([name, value]): [string, string] => [getAttributeLabel(name), String(value)]),
	]
	return all.filter(([, value]) => value)
})

const links = computed(() => [
	...getLinks('out', scanStore.scan?.out.get(props.id)),
	...getLinks('in', scanStore.scan?.in.get(props.id)),
])

function getLinks(direction: 'in' | 'out', edges: ScanEdge[] = []) {
	return [...Map.groupBy(edges, edge => edge.kind)].map(([kind, sameKind]) => ({
		label: getLinkLabel(kind, direction),
		links: sameKind.map(edge => ({
			edge,
			other: scanStore.scan!.nodes.get(direction === 'in' ? edge.from : edge.to)!,
		})),
	}))
}

function getAddresses({listens}: ScanNode): string {
	return listens
		.map(({address, port, protocol}) => `${address.includes(':') ? `[${address}]` : address}:${port} ${protocol}`)
		.join(', ')
}

/** How boxray knows about a link. */
function getReason({confidence, evidence}: ScanEdge): string {
	const details = evidence.map(({detail, collector}) => `${detail} (${collector})`).join(', ')
	return [getConfidenceLabel(confidence), details].filter(Boolean).join(': ')
}
</script>

<style scoped>
.kind {
	margin-block-start: -1rem;
}

dl {
	display: grid;
	gap: 0.5rem;

	div {
		display: grid;
		grid-template-columns: 6rem 1fr;
		gap: 0.75rem;
	}
}

a,
dd,
.reason {
	overflow-wrap: anywhere;
}

li {
	margin-block-start: 0.6rem;
}

.reason {
	font-size: 0.9rem;
}
</style>
