<template>
	<header class="flex flex-wrap items-center gap-x-3 gap-y-2 border-b bg-card px-5 py-3">
		<h1 class="text-xl font-semibold wrap-anywhere">
			{{ scan.host.name }}
		</h1>
		<p class="me-auto text-sm text-muted-foreground">
			{{ date }}
		</p>
		<Badge
			v-if="firewall"
			:variant="firewall.active ? 'secondary' : 'destructive'"
		>
			{{ $t(firewall.active ? 'header.firewallOn' : 'header.firewallOff', {tool: firewall.tool.toUpperCase()}) }}
		</Badge>
		<Button
			variant="outline"
			@click="$router.push({name: 'notDrawn'})"
		>
			<Badge
				v-if="serious > 0"
				variant="destructive"
			>
				{{ $t('header.toLookAt', {n: serious}) }}
			</Badge>
			{{ $t('header.notDrawn', {n: hidden}) }}
		</Button>
		<Button
			variant="outline"
			@click="pickFile()"
		>
			<FolderOpen />
			{{ $t('header.openAnother') }}
		</Button>
	</header>
</template>

<script setup lang="ts">
import {FolderOpen} from '@lucide/vue'
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'

import type {Scan} from '@/client/scan'
import {Badge} from '@/components/ui/badge'
import {Button} from '@/components/ui/button'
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

const firewall = computed(() => props.scan.firewalls.find(({active}) => active) ?? props.scan.firewalls[0])

const date = computed(() => {
	const started = new Date(props.scan.scan.started_at)
	if (Number.isNaN(started.getTime())) {
		return ''
	}
	return new Intl.DateTimeFormat(locale.value, {dateStyle: 'medium', timeStyle: 'short'}).format(started)
})
</script>
