<template>
	<header class="flex flex-wrap items-center gap-x-3 gap-y-2 border-b bg-card px-5 py-3">
		<Button
			variant="ghost"
			size="icon"
			:aria-label="$t('header.back')"
			@click="$router.push({name: 'home'})"
		>
			<ArrowLeft />
		</Button>
		<h1 class="text-xl font-semibold wrap-anywhere">
			{{ machine?.name ?? scan.host.name }}
		</h1>
		<select
			v-if="machine && machine.scans.length > 1"
			class="me-auto h-9 rounded-md border bg-transparent px-2 text-sm text-muted-foreground outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50"
			:aria-label="$t('header.scans')"
			:value="selected"
			@change="$router.push({name: 'scan', params: {scan: ($event.target as HTMLSelectElement).value}})"
		>
			<option
				v-for="{id, started_at: startedAt} in machine.scans"
				:key="id"
				:value="id"
			>
				{{ formatDate(startedAt) }}
			</option>
		</select>
		<p
			v-else
			class="me-auto text-sm text-muted-foreground"
		>
			{{ formatDate(scan.scan.started_at) }}
		</p>
		<Button
			v-if="changes !== undefined"
			:variant="comparing ? 'secondary' : 'outline'"
			@click="$router.push({name: 'scan.changes'})"
		>
			<GitCompareArrows />
			{{ $t('header.changes', changes) }}
		</Button>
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
			v-if="canSave"
			@click="$router.push({name: 'scan.save'})"
		>
			<Save />
			{{ $t('machines.save') }}
		</Button>
		<Button
			variant="outline"
			@click="pickFile()"
		>
			<FolderOpen />
			{{ $t('header.openAnother') }}
		</Button>
		<LanguageSelect />
	</header>
</template>

<script setup lang="ts">
import {ArrowLeft, FolderOpen, GitCompareArrows, Save} from '@lucide/vue'
import {computed} from 'vue'

import type {Machine} from '@/client/machines'
import type {Scan} from '@/client/scan'
import LanguageSelect from '@/components/misc/LanguageSelect.vue'
import {Badge} from '@/components/ui/badge'
import {Button} from '@/components/ui/button'
import {useDate} from '@/composables/useDate'
import {useFilePicker} from '@/composables/useFilePicker'

const props = defineProps<{
	scan: Scan
	/** The machine that it is saved under, if it is. */
	machine?: Machine
	/** Which of its scans this is. */
	selected: string
	canSave: boolean
	/** How many since an earlier scan. Undefined without one. */
	changes?: number
	/** Are they on the diagram? */
	comparing: boolean
	/** How many problems are serious. */
	serious: number
	/** How many things are not in the diagram. */
	hidden: number
}>()

const {formatDate} = useDate()
const {pickFile} = useFilePicker()

const firewall = computed(() => props.scan.firewalls.find(({active}) => active) ?? props.scan.firewalls[0])
</script>
