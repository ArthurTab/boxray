<template>
	<span class="node-icon">
		<svg
			viewBox="0 0 24 24"
			width="20"
			height="20"
			aria-hidden="true"
		>
			<path
				:d="icon.path"
				:fill="icon.color"
			/>
		</svg>
	</span>
</template>

<script setup lang="ts">
import {computed} from 'vue'

import type {ScanNode} from '@/client/scan'
import {getIcon} from '@/helpers/getIcon'

const props = defineProps<{node: ScanNode}>()

const icon = computed(() => getIcon(props.node))
</script>

<style scoped>
.node-icon {
	display: grid;
	flex: none;
	place-items: center;
	inline-size: 34px;
	block-size: 34px;
	border-radius: 8px;
	background: var(--logo-background);
}
</style>
