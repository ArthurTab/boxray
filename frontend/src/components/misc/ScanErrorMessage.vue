<template>
	<p
		v-if="scanStore.error"
		class="error"
		role="alert"
	>
		{{ $t(`import.errors.${scanStore.error.code}`, {version: scanStore.error.version}) }}
	</p>
</template>

<script setup lang="ts">
import {useScanStore} from '@/stores/scan'

const scanStore = useScanStore()
</script>

<style scoped>
.error {
	padding: 0.6rem 0.9rem;
	border: 1px solid var(--danger);
	border-radius: 8px;
	color: var(--danger);
}
</style>
