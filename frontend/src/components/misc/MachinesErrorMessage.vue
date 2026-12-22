<template>
	<Alert
		v-if="machinesStore.error !== undefined"
		variant="destructive"
	>
		<CircleAlert />
		<AlertDescription>
			{{ machinesStore.error ? $t('machines.refused', {reason: machinesStore.error}) : $t('machines.noAnswer') }}
		</AlertDescription>
	</Alert>
</template>

<script setup lang="ts">
import {CircleAlert} from '@lucide/vue'

import {Alert, AlertDescription} from '@/components/ui/alert'
import {useMachinesStore} from '@/stores/machines'

const machinesStore = useMachinesStore()
</script>
