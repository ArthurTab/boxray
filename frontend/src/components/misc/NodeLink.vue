<template>
	<!-- What is gone can only be opened while it is on the diagram. -->
	<Button
		v-if="scanStore.scan?.nodes.has(node.id)"
		variant="link"
		class="h-auto p-0 text-start wrap-anywhere whitespace-normal"
		@click="$router.push({name: 'node.details', params: {id: node.id}})"
	>
		{{ getShortName(readNode(node)) }}
	</Button>
	<span
		v-else
		class="text-sm font-medium wrap-anywhere"
	>{{ getShortName(readNode(node)) }}</span>
</template>

<script setup lang="ts">
import type {ScanNode} from '@/client/scan'
import {Button} from '@/components/ui/button'
import {getShortName} from '@/helpers/names'
import {readNode} from '@/helpers/parseScan'
import {useScanStore} from '@/stores/scan'

defineProps<{node: ScanNode}>()

const scanStore = useScanStore()
</script>
