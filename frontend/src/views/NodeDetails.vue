<template>
	<SidePanel
		v-if="node"
		:title="getShortName(node)"
		@close="$router.push({name: 'scan'})"
	>
		<template #subtitle>
			<Badge variant="secondary">
				{{ getKindLabel(node.kind) }}
			</Badge>
		</template>
		<section v-if="mark">
			<h3 class="font-semibold">
				<span :class="MARK_STYLES[mark]">{{ MARK_SIGNS[mark] }}</span>
				{{ $t(`changes.details.${mark}`) }}
			</h3>
			<ChangedFields
				v-if="changed"
				:kind="node.kind"
				:fields="changed.fields"
			/>
		</section>
		<section v-if="problems.length > 0">
			<h3 class="font-semibold">
				{{ $t('problems.title') }}
			</h3>
			<ul>
				<li
					v-for="problem in problems"
					:key="problem.text"
					class="mt-2 text-sm wrap-anywhere"
					:class="{'border-s-3 border-destructive ps-3': problem.serious}"
				>
					{{ getSentence(problem.text) }}
					<p class="mt-1 text-muted-foreground">
						{{ getMessage(problem.fix ?? '') }}
					</p>
				</li>
			</ul>
		</section>
		<Button
			v-if="url"
			as="a"
			variant="outline"
			:href="url"
			target="_blank"
			rel="noreferrer noopener"
		>
			<ExternalLink />
			{{ $t('node.open', {url: node.name}) }}
		</Button>
		<dl
			v-if="facts.length > 0"
			class="grid gap-2 text-sm"
		>
			<div
				v-for="[label, value] in facts"
				:key="label"
				class="grid grid-cols-[6rem_1fr] gap-3"
			>
				<dt class="text-muted-foreground">
					{{ label }}
				</dt>
				<dd class="wrap-anywhere">
					{{ value }}
				</dd>
			</div>
		</dl>
		<section v-if="siteAccess">
			<h3 class="font-semibold">
				{{ $t('access.title') }}
			</h3>
			<p class="mt-2 text-sm wrap-anywhere">
				{{ siteAccess }}
			</p>
		</section>
		<section v-if="node.listens.length > 0">
			<h3 class="font-semibold">
				{{ $t('node.listens') }}
			</h3>
			<ul>
				<li
					v-for="(listen, i) in node.listens"
					:key="i"
					class="mt-2 text-sm wrap-anywhere"
				>
					{{ getAddress(listen) }}
					<p class="text-muted-foreground">
						{{ getExposure(listen) }}
					</p>
				</li>
			</ul>
		</section>
		<section
			v-for="group in links"
			:key="group.label"
		>
			<h3 class="font-semibold">
				{{ group.label }}
			</h3>
			<ul>
				<li
					v-for="{edge, other} in group.links"
					:key="edge.id"
					class="mt-2"
				>
					<Button
						variant="link"
						class="h-auto p-0 text-start wrap-anywhere whitespace-normal"
						@click="$router.push({name: 'node.details', params: {id: other.id}})"
					>
						{{ getShortName(other) }}
					</Button>
					<p class="text-sm wrap-anywhere text-muted-foreground">
						{{ getReason(edge) }}
					</p>
				</li>
			</ul>
		</section>
	</SidePanel>
</template>

<script setup lang="ts">
import {ExternalLink} from '@lucide/vue'
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'

import type {ScanEdge, ScanNode} from '@/client/scan'
import ChangedFields from '@/components/misc/ChangedFields.vue'
import SidePanel from '@/components/misc/SidePanel.vue'
import {Badge} from '@/components/ui/badge'
import {Button} from '@/components/ui/button'
import {useAccess} from '@/composables/useAccess'
import {useLabels} from '@/composables/useLabels'
import {MARK_SIGNS, MARK_STYLES} from '@/constants/marks'
import {getSiteUrl} from '@/helpers/getSiteUrl'
import {getMarks} from '@/helpers/mergeChanges'
import {getShortName} from '@/helpers/names'
import {useScanStore} from '@/stores/scan'

const props = defineProps<{id: string}>()

const {t} = useI18n()
const {getKindLabel, getLinkLabel, getConfidenceLabel, getAttributeLabel, getAttributeValue, getReachLabel, getVerdictLabel, getStateLabel, getMessage} = useLabels()
const {getPortAccess, getSiteAccess} = useAccess()
const scanStore = useScanStore()

const node = computed(() => scanStore.scan?.nodes.get(props.id))
const mark = computed(() => scanStore.comparing && scanStore.changes ? getMarks(scanStore.changes).get(props.id) : undefined)
const changed = computed(() => scanStore.changes?.changed.find(({node: {id}}) => id === props.id))
const problems = computed(() => scanStore.problems.filter(problem => problem.node && problem.node === node.value))
const siteAccess = computed(() => scanStore.scan && node.value && getSiteAccess(scanStore.scan, node.value))
const url = computed(() => node.value && getSiteUrl(node.value))

/** Attributes that the text about access already tells. */
const EXPLAINED = ['reach', 'limited_to', 'limited_by']

const facts = computed(() => {
	if (!node.value) {
		return []
	}
	const {kind, state, parent, attributes} = node.value
	const all: [label: string, value: string | undefined][] = [
		[t('node.state'), state && getStateLabel(kind, state)],
		[t('node.project'), parent && (scanStore.scan?.nodes.get(parent)?.name ?? parent)],
		...Object.entries(attributes).filter(([name]) => !siteAccess.value || !EXPLAINED.includes(name)).map(([name, value]): [string, string] => [getAttributeLabel(name), getAttributeValue(name, String(value))]),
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

/** Without the name in front, as it is the title. */
function getSentence(text = ''): string {
	const message = getMessage(text)
	return message.charAt(0).toLocaleUpperCase() + message.slice(1)
}

/** Where a port listens, then who can reach it and what the firewall says. */
function getAddress({address, port, protocol}: ScanNode['listens'][number]): string {
	return `${address.includes(':') ? `[${address}]` : address}:${port} ${protocol}`
}

function getExposure(listen: ScanNode['listens'][number]): string {
	const access = scanStore.scan && getPortAccess(scanStore.scan, listen)
	if (access) {
		return access
	}
	const {reach, firewall, interface: device} = listen
	const who = reach && [getReachLabel(reach), device && `(${device})`].filter(Boolean).join(' ')
	return [who, firewall && getVerdictLabel(firewall)].filter(Boolean).join(' · ')
}

/** How boxray knows about a link. */
function getReason({confidence, evidence}: ScanEdge): string {
	const details = evidence.map(({detail, collector}) => `${getMessage(detail)} (${collector})`).join(', ')
	return [getConfidenceLabel(confidence), details].filter(Boolean).join(': ')
}
</script>
