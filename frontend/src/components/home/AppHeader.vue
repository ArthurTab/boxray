<template>
	<header>
		<h1>{{ scan.host.name }}</h1>
		<p class="has-text-light">
			{{ date }}
		</p>
		<BaseButton
			class="not-drawn"
			@click="$router.push({name: 'notDrawn'})"
		>
			<template v-if="serious > 0">
				<strong>{{ $t('header.toLookAt', {n: serious}) }}</strong>,
			</template>
			{{ $t('header.notDrawn', {n: hidden}) }}
		</BaseButton>
		<BaseButton @click="pickFile()">
			{{ $t('header.openAnother') }}
		</BaseButton>
	</header>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'

import type {Scan} from '@/client/scan'
import BaseButton from '@/components/base/BaseButton.vue'
import {useFilePicker} from '@/composables/useFilePicker'

const props = defineProps<{
	scan: Scan
	/** How many problems are serious. */
	serious: number
	/** How many things are not in the diagram. */
	hidden: number
}>()

const {locale} = useI18n()
const {pickFile} = useFilePicker()

const date = computed(() => {
	const started = new Date(props.scan.scan.started_at)
	if (Number.isNaN(started.getTime())) {
		return ''
	}
	return new Intl.DateTimeFormat(locale.value, {dateStyle: 'medium', timeStyle: 'short'}).format(started)
})
</script>

<style scoped>
header {
	display: flex;
	flex-wrap: wrap;
	align-items: center;
	gap: 0.5rem 0.75rem;
	padding: 0.75rem 1.25rem;
	border-block-end: 1px solid var(--border);
	background: var(--surface);
}

h1 {
	font-size: 1.375rem;
	overflow-wrap: anywhere;
}

.not-drawn {
	margin-inline-start: auto;
}

strong {
	color: var(--danger);
	font-weight: 600;
}
</style>
