<template>
	<div class="tools">
		<p class="has-text-light legend">
			<span class="is-open-port">1234</span> {{ $t('diagram.legend') }}
		</p>
		<BaseButton
			:aria-label="$t('diagram.zoomOut')"
			@click="$emit('zoom', 1 / STEP)"
		>
			−
		</BaseButton>
		<BaseButton
			:aria-label="$t('diagram.zoomIn')"
			@click="$emit('zoom', STEP)"
		>
			+
		</BaseButton>
		<BaseButton @click="$emit('fit')">
			{{ $t('diagram.fit') }}
		</BaseButton>
	</div>
</template>

<script setup lang="ts">
import BaseButton from '@/components/base/BaseButton.vue'

defineEmits<{
	zoom: [factor: number]
	fit: []
}>()

const STEP = 1.25
</script>

<style scoped>
.tools {
	display: flex;
	align-items: center;
	gap: 0.4rem;
	cursor: default;
}

.legend {
	margin-inline-end: 0.6rem;
	font-size: 0.875rem;
}

@media (max-width: 40rem) {
	.legend {
		display: none;
	}
}
</style>
