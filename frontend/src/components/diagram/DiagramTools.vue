<template>
	<div class="flex cursor-default items-center gap-1.5">
		<p class="me-2 text-sm text-muted-foreground max-sm:hidden">
			<span
				v-for="access in (['local', 'limited', 'open'] as const)"
				:key="access"
				class="ms-4"
			>
				<span :class="PORT_STYLES[access]">1234</span> {{ $t(`diagram.legend.${access}`) }}
			</span>
		</p>
		<Button
			variant="outline"
			size="icon"
			:aria-label="$t('diagram.zoomOut')"
			@click="$emit('zoom', 1 / STEP)"
		>
			<Minus />
		</Button>
		<Button
			variant="outline"
			size="icon"
			:aria-label="$t('diagram.zoomIn')"
			@click="$emit('zoom', STEP)"
		>
			<Plus />
		</Button>
		<Button
			variant="outline"
			size="icon"
			:aria-label="$t('diagram.fit')"
			@click="$emit('fit')"
		>
			<Maximize />
		</Button>
	</div>
</template>

<script setup lang="ts">
import {Maximize, Minus, Plus} from '@lucide/vue'

import {Button} from '@/components/ui/button'
import {PORT_STYLES} from '@/constants/portStyles'

defineEmits<{
	zoom: [factor: number]
	fit: []
}>()

const STEP = 1.25
</script>
