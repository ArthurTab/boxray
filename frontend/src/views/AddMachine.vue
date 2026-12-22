<template>
	<SidePanel
		:title="$t('machines.add')"
		@close="$router.push({name: 'home'})"
	>
		<form
			class="grid gap-5"
			@submit.prevent="submit"
		>
			<MachineNameField v-model="name" />
			<div class="grid gap-2">
				<Label for="host">{{ $t('machines.host') }}</Label>
				<Input
					id="host"
					v-model="host"
					required
					pattern="[^\s\-]\S*"
					:placeholder="$t('machines.hostExample')"
					autocapitalize="none"
					autocomplete="off"
					spellcheck="false"
					aria-describedby="host-help"
				/>
				<p
					id="host-help"
					class="text-sm text-muted-foreground"
				>
					{{ $t('machines.hostHelp') }}
				</p>
			</div>
			<div class="grid gap-2">
				<Label>
					<input
						v-model="sudo"
						type="checkbox"
						class="size-4 accent-primary"
						aria-describedby="sudo-help"
					>
					{{ $t('machines.sudo') }}
				</Label>
				<p
					id="sudo-help"
					class="text-sm text-muted-foreground"
				>
					{{ $t('machines.sudoHelp') }}
				</p>
			</div>
			<MachinesErrorMessage />
			<Button type="submit">
				{{ $t('machines.scan') }}
			</Button>
		</form>
	</SidePanel>
</template>

<script setup lang="ts">
import {ref} from 'vue'
import {useRoute, useRouter} from 'vue-router'

import MachineNameField from '@/components/home/MachineNameField.vue'
import MachinesErrorMessage from '@/components/misc/MachinesErrorMessage.vue'
import SidePanel from '@/components/misc/SidePanel.vue'
import {Button} from '@/components/ui/button'
import {Input} from '@/components/ui/input'
import {Label} from '@/components/ui/label'
import {useMachinesStore} from '@/stores/machines'

const router = useRouter()
const machinesStore = useMachinesStore()

// Filled in when a scan failed, or when the address of a machine is missing.
const {query} = useRoute()
const name = ref(String(query.name ?? ''))
const host = ref(String(query.host ?? ''))
const sudo = ref(query.sudo === 'true')

async function submit() {
	if (await machinesStore.start(name.value, {host: host.value, sudo: sudo.value})) {
		await router.push({name: 'home'})
	}
}
</script>
