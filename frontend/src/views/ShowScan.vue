<template>
	<template v-if="scanStore.scan && scanStore.diagram">
		<AppHeader
			:scan="scanStore.scan"
			:machine="saved"
			:selected="props.scan"
			:serious="scanStore.problems.filter(problem => problem.serious).length"
			:hidden="scanStore.diagram.hidden.length"
			:changes="scanStore.changes && countChanges(scanStore.changes)"
			:comparing="scanStore.comparing"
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
import {computed, onUnmounted, ref, watch} from 'vue'
import {useRouter} from 'vue-router'

import DiagramCanvas from '@/components/diagram/DiagramCanvas.vue'
import AppHeader from '@/components/home/AppHeader.vue'
import ScanErrorMessage from '@/components/misc/ScanErrorMessage.vue'
import {OPENED} from '@/constants/openedScan'
import {getEarlierScans} from '@/helpers/machines'
import {countChanges} from '@/helpers/mergeChanges'
import {useMachinesStore} from '@/stores/machines'
import {useScanStore} from '@/stores/scan'

const props = defineProps<{machine: string, scan: string}>()

const router = useRouter()
const scanStore = useScanStore()
const machinesStore = useMachinesStore()

/** The scan that is on screen, once it is. */
const shownScan = ref<string>()
const saved = computed(() => machinesStore.machines.find(({name}) => name === props.machine))

watch(() => [props.machine, props.scan] as const, async ([machine, scan]) => {
	shownScan.value = undefined
	const shown = machine === OPENED ? scanStore.showOpened() : await scanStore.showSaved(machine, scan)
	if (!shown) {
		await router.replace({name: 'home'}) // a removed scan, or a file that a reload forgot
	} else if (scan === props.scan) {
		shownScan.value = scan
	}
}, {immediate: true})

// The one before, until the reader chooses another.
const previous = computed(() => getEarlierScans(saved.value, props.scan)[0]?.id)
watch([() => scanStore.scan !== undefined && shownScan.value, previous], ([shown, since]) => {
	if (shown && since && !scanStore.changes) {
		scanStore.compare(props.machine, props.scan, since)
	}
}, {immediate: true})

machinesStore.load()
onUnmounted(() => scanStore.close())
</script>
