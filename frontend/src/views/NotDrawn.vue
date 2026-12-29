<template>
	<SidePanel
		:title="$t('notDrawn.title')"
		@close="$router.push({name: 'scan'})"
	>
		<section v-if="scanStore.problems.length > 0">
			<h3 class="font-semibold">
				{{ $t('notDrawn.toKnow') }}
			</h3>
			<ul>
				<li
					v-for="(problem, i) in scanStore.problems"
					:key="i"
					class="mt-2 text-sm wrap-anywhere"
					:class="{'border-s-3 border-destructive ps-3': problem.serious}"
				>
					<Button
						v-if="problem.node"
						variant="link"
						class="h-auto p-0 text-start wrap-anywhere whitespace-normal"
						@click="openNode(problem.node.id)"
					>
						{{ getShortName(problem.node) }}
					</Button>
					<strong v-if="problem.collector">{{ problem.collector }}</strong>
					{{ problem.key ? $t(`problems.${problem.key}`) : getMessage(problem.text ?? '') }}
					<p
						v-if="problem.fix"
						class="mt-1 text-muted-foreground"
					>
						{{ getMessage(problem.fix) }}
					</p>
				</li>
			</ul>
		</section>
		<section
			v-for="firewall in scanStore.scan?.firewalls"
			:key="`${firewall.tool} ${firewall.family}`"
		>
			<h3 class="font-semibold">
				{{ $t('firewall.title', {tool: firewall.tool.toUpperCase(), family: firewall.family === 'ipv6' ? 'IPv6' : 'IPv4'}) }}
			</h3>
			<p
				v-if="!firewall.active"
				class="mt-2 text-sm"
			>
				{{ $t('firewall.inactive') }}
			</p>
			<ul
				v-else
				class="mt-2 grid gap-1.5 text-sm wrap-anywhere"
			>
				<li
					v-for="(rule, i) in firewall.rules"
					:key="i"
				>
					{{ getRule(rule) }}
				</li>
				<li v-if="firewall.incoming">
					{{ $t('firewall.otherwise', {action: getActionLabel(firewall.incoming)}) }}
				</li>
				<li
					v-if="firewall.bypassed_by?.length"
					class="border-s-3 border-destructive ps-3"
				>
					{{ $t('firewall.bypassed', {by: firewall.bypassed_by.join(', ')}) }}
				</li>
				<li
					v-if="firewall.incomplete"
					class="text-muted-foreground"
				>
					{{ $t('firewall.incomplete') }}
				</li>
			</ul>
		</section>
		<section
			v-for="[kind, nodes] in groups"
			:key="kind"
		>
			<h3 class="font-semibold">
				{{ getKindLabel(kind, 2) }}
			</h3>
			<ul>
				<li
					v-for="node in nodes"
					:key="node.id"
					class="mt-1.5 text-sm"
				>
					<Button
						variant="link"
						class="h-auto p-0 text-start wrap-anywhere whitespace-normal"
						@click="openNode(node.id)"
					>
						{{ getShortName(node) }}
					</Button>
					<span
						v-if="node.attributes.schedule"
						class="ms-3 text-muted-foreground"
					>{{ node.attributes.schedule }}</span>
				</li>
			</ul>
		</section>
	</SidePanel>
</template>

<script setup lang="ts">
import {computed} from 'vue'
import {useI18n} from 'vue-i18n'
import {useRouter} from 'vue-router'

import type {ScanFirewall} from '@/client/scan'
import SidePanel from '@/components/misc/SidePanel.vue'
import {Button} from '@/components/ui/button'
import {useLabels} from '@/composables/useLabels'
import {getShortName} from '@/helpers/names'
import {useScanStore} from '@/stores/scan'

const router = useRouter()
const scanStore = useScanStore()
const {t} = useI18n()
const {getKindLabel, getActionLabel, getMessage} = useLabels()

const groups = computed(() => [...Map.groupBy(scanStore.diagram?.hidden ?? [], node => node.kind)])

function getRule({action, protocol, ports, source_ports: sourcePorts, from, to, interface: device}: NonNullable<ScanFirewall['rules']>[number]): string {
	return [
		getActionLabel(action),
		[ports ?? t('firewall.anyPort'), protocol].filter(Boolean).join('/'),
		from && t('firewall.from', {from}),
		sourcePorts && t('firewall.sourcePorts', {ports: sourcePorts}),
		to && t('firewall.to', {to}),
		device && t('firewall.on', {device}),
	].filter(Boolean).join(' ')
}

function openNode(id: string) {
	router.push({name: 'node.details', params: {id}})
}
</script>
