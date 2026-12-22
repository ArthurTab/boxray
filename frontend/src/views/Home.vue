<template>
	<template v-if="scanStore.scan && scanStore.diagram">
		<AppHeader
			:scan="scanStore.scan"
			:serious="scanStore.problems.filter(problem => problem.serious).length"
			:hidden="scanStore.diagram.hidden.length"
		/>
		<ScanErrorMessage class="error" />
		<DiagramCanvas
			:diagram="scanStore.diagram"
			@select="$router.push({name: 'node.details', params: {id: $event}})"
		/>
		<RouterView />
	</template>
	<ImportScan v-else-if="scanStore.ready" />
</template>

<script setup lang="ts">
import DiagramCanvas from '@/components/diagram/DiagramCanvas.vue'
import AppHeader from '@/components/home/AppHeader.vue'
import ImportScan from '@/components/home/ImportScan.vue'
import ScanErrorMessage from '@/components/misc/ScanErrorMessage.vue'
import {useScanStore} from '@/stores/scan'

const scanStore = useScanStore()
</script>

<style scoped>
.error {
	margin: 0.75rem 1.25rem;
}
</style>
