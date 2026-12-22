<template>
	<div
		class="flex h-dvh flex-col data-dropping:outline-4 data-dropping:-outline-offset-8 data-dropping:outline-ring data-dropping:outline-dashed"
		:data-dropping="isDropping || undefined"
		@dragover.prevent="isDropping = true"
		@dragleave.self="isDropping = false"
		@drop.prevent="onDrop"
	>
		<RouterView v-if="scanStore.ready" />
	</div>
</template>

<script setup lang="ts">
import {ref, watchEffect} from 'vue'
import {useRouter} from 'vue-router'

import {useFilePicker} from '@/composables/useFilePicker'
import {openedScan} from '@/constants/openedScan'
import {useScanStore} from '@/stores/scan'

const router = useRouter()
const scanStore = useScanStore()
scanStore.load().then(async () => {
	await router.isReady()
	if (scanStore.openedText && router.currentRoute.value.name === 'home') {
		await router.replace(openedScan) // the file given to boxray ui
	}
})

watchEffect(() => {
	document.title = scanStore.scan ? `${scanStore.scan.host.name} | boxray` : 'boxray'
})

const {openFile} = useFilePicker()
const isDropping = ref(false)

function onDrop(event: DragEvent) {
	isDropping.value = false
	openFile(event.dataTransfer?.files[0])
}
</script>
