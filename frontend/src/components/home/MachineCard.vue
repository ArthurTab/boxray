<template>
	<Card class="gap-3 py-4">
		<CardHeader class="px-4">
			<CardTitle>
				<h2 class="wrap-anywhere">
					{{ machine.name }}
				</h2>
			</CardTitle>
			<CardDescription class="wrap-anywhere">
				{{ machine.local ? $t('machines.local') : machine.host ?? $t('machines.noAddress') }}
			</CardDescription>
			<CardAction class="flex flex-wrap justify-end gap-2">
				<Button
					v-if="latest"
					size="sm"
					@click="$router.push({name: 'scan', params: {machine: machine.name, scan: latest.id}})"
				>
					{{ $t('machines.view') }}
				</Button>
				<Button
					v-if="machine.running"
					size="sm"
					variant="outline"
					@click="machinesStore.stop(machine.name)"
				>
					{{ $t('machines.stop') }}
				</Button>
				<template v-else>
					<Button
						size="sm"
						variant="outline"
						@click="scan"
					>
						<RefreshCw />
						{{ $t('machines.scan') }}
					</Button>
					<Button
						size="icon-sm"
						variant="ghost"
						:aria-label="$t('machines.remove', {name: machine.name})"
						@click="remove"
					>
						<Trash2 />
					</Button>
				</template>
			</CardAction>
		</CardHeader>
		<CardContent class="grid gap-3 px-4 text-sm">
			<p
				role="status"
				class="flex items-center gap-2 text-muted-foreground"
			>
				<template v-if="machine.running">
					<LoaderCircle class="size-4 animate-spin" />
					{{ $t('machines.running') }}
				</template>
				<template v-else-if="latest">
					{{ $t('machines.last', {date: formatDate(latest.started_at)}) }} · {{ $t('machines.count', machine.scans.length) }}
				</template>
			</p>
			<Alert
				v-if="machine.failure"
				variant="destructive"
			>
				<CircleAlert />
				<AlertTitle>{{ $t('machines.failed') }}</AlertTitle>
				<AlertDescription>
					<p v-if="reason">
						{{ $t(`machines.reasons.${reason}`) }}
					</p>
					<pre class="max-h-40 max-w-full overflow-auto font-mono text-xs wrap-anywhere whitespace-pre-wrap">{{ machine.failure }}</pre>
					<p>{{ $t('machines.tryTerminal') }}</p>
					<code class="rounded-sm bg-muted px-1.5 py-0.5 font-mono wrap-anywhere text-foreground select-all">{{ getScanCommand(machine) }}</code>
				</AlertDescription>
			</Alert>
		</CardContent>
	</Card>
</template>

<script setup lang="ts">
import {CircleAlert, LoaderCircle, RefreshCw, Trash2} from '@lucide/vue'
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRouter} from 'vue-router'

import type {Machine} from '@/client/machines'
import {Alert, AlertDescription, AlertTitle} from '@/components/ui/alert'
import {Button} from '@/components/ui/button'
import {Card, CardAction, CardContent, CardDescription, CardHeader, CardTitle} from '@/components/ui/card'
import {useDate} from '@/composables/useDate'
import {getFailure} from '@/helpers/getFailure'
import {getScanCommand} from '@/helpers/machines'
import {useMachinesStore} from '@/stores/machines'

const props = defineProps<{machine: Machine}>()

const router = useRouter()
const machinesStore = useMachinesStore()
const {t} = useI18n()
const {formatDate} = useDate()

const reason = computed(() => getFailure(props.machine.failure ?? ''))
const latest = computed(() => props.machine.scans[0])

async function scan() {
	const {name, host = '', local, sudo = false, failure} = props.machine
	if (local || (host && !failure)) {
		await machinesStore.start(name, {host, sudo})
	} else { // the address or the rights are missing, or may be wrong
		await router.push({name: 'machine.add', query: {name, host, sudo: String(sudo)}})
	}
}

async function remove() {
	const {name, saved} = props.machine
	if (!saved) {
		await machinesStore.stop(name)
	} else if (confirm(t('machines.confirmRemove', {name}))) {
		await machinesStore.remove(name)
	}
}
</script>
