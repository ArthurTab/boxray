<template>
	<main class="grid flex-1 place-content-center justify-items-center gap-4 p-6 text-center">
		<h1 class="text-3xl font-semibold">
			{{ $t('import.title') }}
		</h1>
		<p class="text-muted-foreground">
			{{ $t('import.privacy') }}
		</p>
		<Button @click="pickFile()">
			<FolderOpen />
			{{ $t('import.choose') }}
		</Button>
		<ScanErrorMessage />
		<p class="text-sm text-muted-foreground">
			{{ $t('import.howTo') }} <code class="rounded-sm bg-muted px-1.5 py-0.5 font-mono wrap-anywhere">boxray scan --host my-server -o scan.json</code>
		</p>
	</main>
</template>

<script setup lang="ts">
import {FolderOpen} from '@lucide/vue'

import ScanErrorMessage from '@/components/misc/ScanErrorMessage.vue'
import {Button} from '@/components/ui/button'
import {useFilePicker} from '@/composables/useFilePicker'

const {pickFile} = useFilePicker()
</script>
