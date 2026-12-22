<template>
	<Alert
		v-if="machinesStore.error"
		variant="destructive"
	>
		<CircleAlert />
		<AlertDescription>
			{{ $te(key) || $te(key, 'en') ? $t(key, {reason: machinesStore.error.reason}) : machinesStore.error.reason }}
		</AlertDescription>
	</Alert>
</template>

<script setup lang="ts">
import {CircleAlert} from '@lucide/vue'
import {computed} from 'vue'

import {Alert, AlertDescription} from '@/components/ui/alert'
import {useMachinesStore} from '@/stores/machines'

const machinesStore = useMachinesStore()
const key = computed(() => `machines.errors.${machinesStore.error?.code}`)
</script>
