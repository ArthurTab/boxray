<template>
	<Alert
		v-if="scanStore.error"
		variant="destructive"
		class="w-auto"
	>
		<CircleAlert />
		<AlertDescription>
			{{ $t(`import.errors.${scanStore.error.code}`, {version: scanStore.error.version}) }}
		</AlertDescription>
	</Alert>
</template>

<script setup lang="ts">
import {CircleAlert} from '@lucide/vue'

import {Alert, AlertDescription} from '@/components/ui/alert'
import {useScanStore} from '@/stores/scan'

const scanStore = useScanStore()
</script>
