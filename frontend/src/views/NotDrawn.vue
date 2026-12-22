<template>
	<SidePanel
		:title="$t('notDrawn.title')"
		@close="$router.push({name: 'home'})"
	>
		<section v-if="scanStore.problems.length > 0">
			<h3>{{ $t('notDrawn.toKnow') }}</h3>
			<ul>
				<li
					v-for="(problem, i) in scanStore.problems"
					:key="i"
					:class="{'is-serious': problem.serious}"
				>
					<BaseButton
						v-if="problem.node"
						variant="text"
						@click="openNode(problem.node.id)"
					>
						{{ getShortName(problem.node) }}
					</BaseButton>
					<strong v-if="problem.collector">{{ problem.collector }}</strong>
					{{ problem.key ? $t(`problems.${problem.key}`) : problem.text }}
				</li>
			</ul>
		</section>
		<section
			v-for="[kind, nodes] in groups"
			:key="kind"
		>
			<h3>{{ getKindLabel(kind, 2) }}</h3>
			<ul>
				<li
					v-for="node in nodes"
					:key="node.id"
				>
					<BaseButton
						variant="text"
						@click="openNode(node.id)"
					>
						{{ getShortName(node) }}
					</BaseButton>
					<span
						v-if="node.attributes.schedule"
						class="has-text-light schedule"
					>{{ node.attributes.schedule }}</span>
				</li>
			</ul>
		</section>
	</SidePanel>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useRouter} from 'vue-router'

import BaseButton from '@/components/base/BaseButton.vue'
import SidePanel from '@/components/misc/SidePanel.vue'
import {useLabels} from '@/composables/useLabels'
import {getShortName} from '@/helpers/names'
import {useScanStore} from '@/stores/scan'

const router = useRouter()
const scanStore = useScanStore()
const {getKindLabel} = useLabels()

const groups = computed(() => [...Map.groupBy(scanStore.diagram?.hidden ?? [], node => node.kind)])

function openNode(id: string) {
	router.push({name: 'node.details', params: {id}})
}
</script>

<style scoped>
li {
	margin-block-start: 0.4rem;
	overflow-wrap: anywhere;
}

.is-serious {
	padding-inline-start: 0.7rem;
	border-inline-start: 3px solid var(--danger);
}

.schedule {
	margin-inline-start: 0.6rem;
}
</style>
