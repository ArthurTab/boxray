<template>
	<main>
		<h1>{{ $t('import.title') }}</h1>
		<p class="has-text-light">
			{{ $t('import.privacy') }}
		</p>
		<BaseButton @click="pickFile()">
			{{ $t('import.choose') }}
		</BaseButton>
		<ScanErrorMessage />
		<p class="has-text-light">
			{{ $t('import.howTo') }} <code>boxray scan --host my-server -o scan.json</code>
		</p>
	</main>
</template>

<script setup lang="ts">
import BaseButton from '@/components/base/BaseButton.vue'
import ScanErrorMessage from '@/components/misc/ScanErrorMessage.vue'
import {useFilePicker} from '@/composables/useFilePicker'

const {pickFile} = useFilePicker()
</script>

<style scoped>
main {
	display: grid;
	flex: 1;
	justify-items: center;
	align-content: center;
	gap: 1rem;
	padding: 1.5rem;
	text-align: center;
}

h1 {
	font-size: 2rem;
}
</style>
