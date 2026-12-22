<template>
	<div
		class="flex h-dvh flex-col data-dropping:outline-4 data-dropping:-outline-offset-8 data-dropping:outline-ring data-dropping:outline-dashed"
		:data-dropping="isDropping || undefined"
		@dragover.prevent="isDropping = true"
		@dragleave.self="isDropping = false"
		@drop.prevent="onDrop"
	>
		<RouterView />
	</div>
</template>

<script setup lang="ts">
import {ref, watchEffect} from 'vue'

import {useFilePicker} from '@/composables/useFilePicker'
import {useScanStore} from '@/stores/scan'

const scanStore = useScanStore()
scanStore.load()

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
