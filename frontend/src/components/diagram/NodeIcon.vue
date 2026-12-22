<template>
	<!-- Logos are made for a light background. -->
	<span class="grid size-8.5 shrink-0 place-items-center rounded-lg bg-neutral-100 text-neutral-600">
		<svg
			v-if="logo"
			viewBox="0 0 24 24"
			class="size-5"
			aria-hidden="true"
		>
			<path
				:d="logo.path"
				:fill="`#${logo.hex}`"
			/>
		</svg>
		<component
			:is="sign"
			v-else
			class="size-5"
		/>
	</span>
</template>

<script setup lang="ts">
import {Box, Cloud, Database, ShieldCheck, SquareTerminal, type LucideIcon} from '@lucide/vue'
import {computed} from 'vue'

import type {ScanNode} from '@/client/scan'
import {getLogo} from '@/helpers/getLogo'

const props = defineProps<{node: ScanNode}>()

const logo = computed(() => getLogo(props.node))

const SIGNS: Record<string, LucideIcon> = {container: Box, external: Cloud, vpn: ShieldCheck}

/** For what has no logo. */
const sign = computed(() => {
	if (props.node.attributes.datastore) {
		return Database
	}
	return SIGNS[props.node.kind] ?? SquareTerminal
})
</script>
