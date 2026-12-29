<template>
	<ul class="text-sm wrap-anywhere">
		<li
			v-for="field in fields"
			:key="`${field.name} ${field.port}`"
			class="mt-1"
		>
			<span class="text-muted-foreground">{{ getName(field) }}</span>
			{{ $t('changes.fromTo', {from: getValue(field, field.from), to: getValue(field, field.to)}) }}
		</li>
	</ul>
</template>

<script setup lang="ts">
import {useI18n} from 'vue-i18n'

import type {ChangedField} from '@/client/changes'
import {useLabels} from '@/composables/useLabels'
import {getShortName} from '@/helpers/names'
import {useScanStore} from '@/stores/scan'

const props = defineProps<{kind: string, fields: ChangedField[]}>()

const {t} = useI18n()
const {getAttributeLabel, getAttributeValue, getActionLabel, getStateLabel} = useLabels()
const scanStore = useScanStore()

function getName({name, port = ''}: ChangedField): string {
	switch (name) {
		case 'port': return t('changes.port', {port: port.replace(/\/tcp$/, '')})
		case 'state': return t('node.state')
		case 'leads_to': return t('changes.leadsTo')
		case 'incoming': return t('changes.incoming')
	}
	return getAttributeLabel(name)
}

function getValue({name}: ChangedField, value: string): string {
	if (!value) {
		return t(name === 'port' ? 'changes.closed' : 'changes.none')
	}
	switch (name) {
		case 'port': return t(`diagram.legend.${value}`)
		case 'state': return getStateLabel(props.kind, value)
		case 'incoming': return ['active', 'inactive'].includes(value) ? getStateLabel('', value) : getActionLabel(value)
		case 'leads_to': return value.split(',').map(id => {
			const node = scanStore.scan?.nodes.get(id)
			return node ? getShortName(node) : id
		}).join(', ')
	}
	return getAttributeValue(name, value)
}
</script>
