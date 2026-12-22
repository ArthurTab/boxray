<template>
	<template v-if="scanStore.scan && scanStore.diagram">
		<AppHeader
			:scan="scanStore.scan"
			:machine="saved"
			:selected="props.scan"
			:serious="scanStore.problems.filter(problem => problem.serious).length"
			:hidden="scanStore.diagram.hidden.length"
			:can-save="machine === OPENED && machinesStore.available"
		/>
		<ScanErrorMessage class="mx-5 my-3" />
		<DiagramCanvas
			:diagram="scanStore.diagram"
			@select="$router.push({name: 'node.details', params: {id: $event}})"
		/>
		<RouterView />
	</template>
</template>

<script setup lang="ts">
import {computed, onUnmounted, watch} from 'vue'
import {useRouter} from 'vue-router'

import DiagramCanvas from '@/components/diagram/DiagramCanvas.vue'
import AppHeader from '@/components/home/AppHeader.vue'
import ScanErrorMessage from '@/components/misc/ScanErrorMessage.vue'
import {OPENED} from '@/constants/openedScan'
import {useMachinesStore} from '@/stores/machines'
import {useScanStore} from '@/stores/scan'

const props = defineProps<{machine: string, scan: string}>()

const router = useRouter()
const scanStore = useScanStore()
const machinesStore = useMachinesStore()

const saved = computed(() => machinesStore.machines.find(({name}) => name === props.machine))

watch(() => [props.machine, props.scan] as const, async ([machine, scan]) => {
	const shown = machine === OPENED ? scanStore.showOpened() : await scanStore.showSaved(machine, scan)
	if (!shown) {
		await router.replace({name: 'home'}) // a removed scan, or a file that a reload forgot
	}
}, {immediate: true})

machinesStore.load()
onUnmounted(() => scanStore.close())
</script>
