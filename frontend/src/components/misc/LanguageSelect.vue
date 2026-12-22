<template>
	<NativeSelect
		:model-value="$i18n.locale"
		:aria-label="$t('misc.language')"
		@update:modelValue="setLocale($event as Locale)"
	>
		<NativeSelectOption
			v-for="(name, locale) in LOCALE_NAMES"
			:key="locale"
			:value="locale"
			:lang="locale"
		>
			{{ name }}
		</NativeSelectOption>
	</NativeSelect>
</template>

<script setup lang="ts">
import {NativeSelect, NativeSelectOption} from '@/components/ui/native-select'
import {LOCALE_NAMES, setLocale, type Locale} from '@/i18n'
</script>
