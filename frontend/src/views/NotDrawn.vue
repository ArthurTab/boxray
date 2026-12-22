<template>
	<SidePanel
		:title="$t('notDrawn.title')"
		@close="$router.push({name: 'home'})"
	>
		<section v-if="scanStore.problems.length > 0">
			<h3 class="font-semibold">
				{{ $t('notDrawn.toKnow') }}
			</h3>
			<ul>
				<li
					v-for="(problem, i) in scanStore.problems"
					:key="i"
					class="mt-2 text-sm wrap-anywhere"
					:class="{'border-s-3 border-destructive ps-3': problem.serious}"
				>
					<Button
						v-if="problem.node"
						variant="link"
						class="h-auto p-0 text-start wrap-anywhere whitespace-normal"
						@click="openNode(problem.node.id)"
					>
						{{ getShortName(problem.node) }}
					</Button>
					<strong v-if="problem.collector">{{ problem.collector }}</strong>
					{{ problem.key ? $t(`problems.${problem.key}`) : problem.text }}
				</li>
			</ul>
		</section>
		<section
			v-for="[kind, nodes] in groups"
			:key="kind"
		>
			<h3 class="font-semibold">
				{{ getKindLabel(kind, 2) }}
			</h3>
			<ul>
				<li
					v-for="node in nodes"
					:key="node.id"
					class="mt-1.5 text-sm"
				>
					<Button
						variant="link"
						class="h-auto p-0 text-start wrap-anywhere whitespace-normal"
						@click="openNode(node.id)"
					>
						{{ getShortName(node) }}
					</Button>
					<span
						v-if="node.attributes.schedule"
						class="ms-3 text-muted-foreground"
					>{{ node.attributes.schedule }}</span>
				</li>
			</ul>
		</section>
	</SidePanel>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useRouter} from 'vue-router'

import SidePanel from '@/components/misc/SidePanel.vue'
import {Button} from '@/components/ui/button'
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
