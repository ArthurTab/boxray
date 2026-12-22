<template>
	<main
		v-if="machinesStore.machines.length > 0"
		class="mx-auto grid w-full max-w-3xl content-start gap-4 overflow-y-auto p-6"
	>
		<div class="flex flex-wrap items-center gap-2">
			<h1 class="me-auto text-2xl font-semibold">
				{{ $t('machines.title') }}
			</h1>
			<LanguageSelect />
			<Button
				variant="outline"
				@click="pickFile()"
			>
				<FolderOpen />
				{{ $t('import.choose') }}
			</Button>
			<Button @click="$router.push({name: 'machine.add'})">
				<Plus />
				{{ $t('machines.add') }}
			</Button>
		</div>
		<MachinesErrorMessage />
		<ScanErrorMessage />
		<ul class="grid gap-3">
			<li
				v-for="machine in machinesStore.machines"
				:key="machine.name"
			>
				<MachineCard :machine="machine" />
			</li>
		</ul>
	</main>
	<ImportScan
		v-else-if="ready"
		:can-add="machinesStore.available"
	/>
	<RouterView v-if="machinesStore.available" />
</template>

<script setup lang="ts">
import {FolderOpen, Plus} from '@lucide/vue'
import {useEventListener} from '@vueuse/core'
import {ref} from 'vue'

import ImportScan from '@/components/home/ImportScan.vue'
import MachineCard from '@/components/home/MachineCard.vue'
import LanguageSelect from '@/components/misc/LanguageSelect.vue'
import MachinesErrorMessage from '@/components/misc/MachinesErrorMessage.vue'
import ScanErrorMessage from '@/components/misc/ScanErrorMessage.vue'
import {Button} from '@/components/ui/button'
import {useFilePicker} from '@/composables/useFilePicker'
import {useMachinesStore} from '@/stores/machines'

const machinesStore = useMachinesStore()
const {pickFile} = useFilePicker()

const ready = ref(false)
machinesStore.load().then(() => ready.value = true)
useEventListener(window, 'focus', machinesStore.load) // back from a scan in a terminal
</script>
