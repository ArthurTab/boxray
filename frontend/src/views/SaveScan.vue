<template>
	<SidePanel
		:title="$t('machines.save')"
		@close="$router.push({name: 'scan'})"
	>
		<form
			class="grid gap-5"
			@submit.prevent="submit"
		>
			<MachineNameField v-model="name" />
			<p
				v-if="exists"
				role="status"
				class="text-sm"
			>
				{{ $t('machines.saveInto', {name}) }}
			</p>
			<MachinesErrorMessage />
			<Button type="submit">
				{{ $t('machines.save') }}
			</Button>
		</form>
	</SidePanel>
</template>

<script setup lang="ts">
import {computed, ref} from 'vue'
import {useRouter} from 'vue-router'

import MachineNameField from '@/components/home/MachineNameField.vue'
import MachinesErrorMessage from '@/components/misc/MachinesErrorMessage.vue'
import SidePanel from '@/components/misc/SidePanel.vue'
import {Button} from '@/components/ui/button'
import {getMachineName} from '@/helpers/machines'
import {useMachinesStore} from '@/stores/machines'
import {useScanStore} from '@/stores/scan'

const router = useRouter()
const machinesStore = useMachinesStore()
const scanStore = useScanStore()

const name = ref(getMachineName(scanStore.scan?.host.name))
const exists = computed(() => machinesStore.machines.some(machine => machine.name === name.value))

async function submit() {
	const saved = scanStore.openedText && await machinesStore.importScan(name.value, scanStore.openedText)
	if (saved) {
		await router.replace({name: 'scan', params: {machine: name.value, scan: saved.id}})
	}
}
</script>
