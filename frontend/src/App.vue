<template>
	<div
		class="app"
		:class="{'is-dropping': isDropping}"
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

<style scoped>
.app {
	display: flex;
	flex-direction: column;
	block-size: 100dvh;
}

.is-dropping {
	outline: 4px dashed var(--primary);
	outline-offset: -8px;
}
</style>
