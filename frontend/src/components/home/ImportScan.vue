<template>
	<main class="relative grid flex-1 place-content-center justify-items-center gap-4 p-6 text-center">
		<div class="absolute end-5 top-3">
			<LanguageSelect />
		</div>
		<h1 class="text-3xl font-semibold">
			{{ $t(canAdd ? 'machines.welcome' : 'import.title') }}
		</h1>
		<p class="text-muted-foreground">
			{{ $t(canAdd ? 'machines.welcomeHelp' : 'import.privacy') }}
		</p>
		<div class="flex flex-wrap justify-center gap-2">
			<Button
				v-if="canAdd"
				@click="$router.push({name: 'machine.add'})"
			>
				<Plus />
				{{ $t('machines.add') }}
			</Button>
			<Button
				:variant="canAdd ? 'outline' : 'default'"
				@click="pickFile()"
			>
				<FolderOpen />
				{{ $t('import.choose') }}
			</Button>
		</div>
		<MachinesErrorMessage />
		<ScanErrorMessage />
		<p
			v-if="!canAdd"
			class="text-sm text-muted-foreground"
		>
			{{ $t('import.howTo') }} <code class="rounded-sm bg-muted px-1.5 py-0.5 font-mono wrap-anywhere">boxray scan --host my-server -o scan.json</code>
		</p>
	</main>
</template>

<script setup lang="ts">
import {FolderOpen, Plus} from '@lucide/vue'

import LanguageSelect from '@/components/misc/LanguageSelect.vue'
import MachinesErrorMessage from '@/components/misc/MachinesErrorMessage.vue'
import ScanErrorMessage from '@/components/misc/ScanErrorMessage.vue'
import {Button} from '@/components/ui/button'
import {useFilePicker} from '@/composables/useFilePicker'

defineProps<{
	/** Whether boxray is there to scan machines. */
	canAdd: boolean
}>()

const {pickFile} = useFilePicker()
</script>
