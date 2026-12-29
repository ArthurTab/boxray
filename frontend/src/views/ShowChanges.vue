<template>
	<SidePanel
		:title="$t('changes.title')"
		@close="$router.push({name: 'scan'})"
	>
		<div class="grid gap-2">
			<Label for="since">{{ $t('changes.since') }}</Label>
			<NativeSelect
				id="since"
				:model-value="since"
				@update:modelValue="scanStore.compare(machine, scan, String($event))"
			>
				<NativeSelectOption
					v-for="{id, started_at: startedAt} in earlier"
					:key="id"
					:value="id"
				>
					{{ formatDate(startedAt) }}
				</NativeSelectOption>
			</NativeSelect>
			<label class="flex items-center gap-2 text-sm">
				<input
					v-model="scanStore.comparing"
					type="checkbox"
				>
				{{ $t('changes.onDiagram') }}
			</label>
		</div>
		<template v-if="changes">
			<Alert v-if="changes.doubts.length > 0">
				<AlertTitle>{{ $t('changes.doubt') }}</AlertTitle>
				<AlertDescription>
					<p
						v-for="{code, collectors} in changes.doubts"
						:key="code"
					>
						{{ $t(`changes.doubts.${code}`, {names: collectors?.join(', ')}) }}
					</p>
				</AlertDescription>
			</Alert>
			<p v-if="countChanges(changes) === 0">
				{{ $t('changes.nothing') }}
			</p>
			<section
				v-for="{key, problems} in problemLists"
				:key="key"
			>
				<h3 class="font-semibold">
					{{ $t(`changes.${key}`) }}
				</h3>
				<ul>
					<li
						v-for="problem in problems"
						:key="`${problem.code} ${problem.node}`"
						class="mt-2 text-sm wrap-anywhere"
						:class="{'border-s-3 border-destructive ps-3': key === 'found' && problem.level !== 'info'}"
					>
						<NodeLink
							v-if="getNode(problem.node)"
							:node="getNode(problem.node)!"
						/>
						{{ getMessage(problem.message) }}
						<p
							v-if="key === 'found'"
							class="mt-1 text-muted-foreground"
						>
							{{ getMessage(problem.fix) }}
						</p>
					</li>
				</ul>
			</section>
			<section
				v-for="{mark, nodes} in nodeLists"
				:key="mark"
			>
				<h3 class="font-semibold">
					<span :class="MARK_STYLES[mark]">{{ MARK_SIGNS[mark] }}</span>
					{{ $t(`changes.${mark}`) }}
				</h3>
				<ul>
					<li
						v-for="node in nodes"
						:key="node.id"
						class="mt-1.5 text-sm"
					>
						<NodeLink :node="node" />
						<span class="ms-2 text-muted-foreground">{{ getKindLabel(node.kind) }}</span>
					</li>
				</ul>
			</section>
			<section v-if="changes.changed.length > 0">
				<h3 class="font-semibold">
					<span :class="MARK_STYLES.changed">{{ MARK_SIGNS.changed }}</span>
					{{ $t('changes.changed') }}
				</h3>
				<ul>
					<li
						v-for="{node, fields} in changes.changed"
						:key="node.id || node.name"
						class="mt-2"
					>
						<NodeLink
							v-if="node.id"
							:node="node"
						/>
						<span
							v-else
							class="text-sm font-medium"
						>{{ node.name }}</span>
						<ChangedFields
							:kind="node.kind"
							:fields="fields"
						/>
					</li>
				</ul>
			</section>
			<section v-if="links.length > 0">
				<h3 class="font-semibold">
					{{ $t('changes.links') }}
				</h3>
				<ul>
					<li
						v-for="{edge, mark} in links"
						:key="edge.id"
						class="mt-1.5 text-sm wrap-anywhere"
					>
						<span
							role="img"
							class="font-semibold"
							:class="MARK_STYLES[mark]"
							:aria-label="$t(`changes.marks.${mark}`)"
						>{{ MARK_SIGNS[mark] }}</span>
						{{ getName(edge.from) }} → {{ getName(edge.to) }}
						<span class="text-muted-foreground">{{ getLinkLabel(edge.kind, 'out') }}</span>
					</li>
				</ul>
			</section>
		</template>
	</SidePanel>
</template>

<script setup lang="ts">
import {computed, watch} from 'vue'

import ChangedFields from '@/components/misc/ChangedFields.vue'
import NodeLink from '@/components/misc/NodeLink.vue'
import SidePanel from '@/components/misc/SidePanel.vue'
import {Alert, AlertDescription, AlertTitle} from '@/components/ui/alert'
import {Label} from '@/components/ui/label'
import {NativeSelect, NativeSelectOption} from '@/components/ui/native-select'
import {useDate} from '@/composables/useDate'
import {useLabels} from '@/composables/useLabels'
import {MARK_SIGNS, MARK_STYLES} from '@/constants/marks'
import {getEarlierScans} from '@/helpers/machines'
import {countChanges, getOwnLinks} from '@/helpers/mergeChanges'
import {getShortName} from '@/helpers/names'
import {useMachinesStore} from '@/stores/machines'
import {useScanStore} from '@/stores/scan'

const props = defineProps<{machine: string, scan: string}>()

const scanStore = useScanStore()
const machinesStore = useMachinesStore()
const {formatDate} = useDate()
const {getKindLabel, getLinkLabel, getMessage} = useLabels()

const changes = computed(() => scanStore.changes)
const earlier = computed(() => getEarlierScans(machinesStore.machines.find(({name}) => name === props.machine), props.scan))
const since = computed(() => changes.value?.since ?? earlier.value[0]?.id)

// Whoever opens this wants to see them. The box takes them away again.
watch(changes, (now, before) => {
	if (now && !before) {
		scanStore.comparing = true
	}
}, {immediate: true})

const problemLists = computed(() => (['found', 'solved'] as const)
	.map(key => ({key, problems: changes.value?.[key] ?? []}))
	.filter(({problems}) => problems.length > 0))
const nodeLists = computed(() => (['added', 'removed'] as const)
	.map(mark => ({mark, nodes: changes.value?.[mark] ?? []}))
	.filter(({nodes}) => nodes.length > 0))
const links = computed(() => changes.value ? getOwnLinks(changes.value) : [])

const getNode = (id = '') => scanStore.scan?.nodes.get(id)

function getName(id: string): string {
	const node = getNode(id)
	return node ? getShortName(node) : id
}
</script>
