<template>
	<div class="grid gap-2">
		<Label for="name">{{ $t('machines.name') }}</Label>
		<Input
			id="name"
			v-model="name"
			required
			:pattern="NAME_PATTERN"
			:maxlength="NAME_LENGTH"
			autocapitalize="none"
			autocomplete="off"
			spellcheck="false"
			aria-describedby="name-help"
		/>
		<p
			id="name-help"
			class="text-sm text-muted-foreground"
		>
			{{ $t('machines.nameHelp') }}
		</p>
	</div>
</template>

<script setup lang="ts">
import {Input} from '@/components/ui/input'
import {Label} from '@/components/ui/label'
import {NAME_LENGTH, NAME_PATTERN} from '@/helpers/machines'

const name = defineModel<string>({required: true})
</script>
