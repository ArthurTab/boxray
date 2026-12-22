<template>
	<Sheet
		default-open
		@update:open="$emit('close')"
	>
		<SheetContent
			class="w-full gap-0 overflow-y-auto sm:max-w-md"
			:aria-describedby="undefined"
		>
			<SheetHeader class="pe-12">
				<SheetTitle class="text-xl wrap-anywhere">
					{{ title }}
				</SheetTitle>
				<slot name="subtitle" />
			</SheetHeader>
			<div class="grid gap-6 px-4 pb-6">
				<slot />
			</div>
		</SheetContent>
	</Sheet>
</template>

<script setup lang="ts">
import {Sheet, SheetContent, SheetHeader, SheetTitle} from '@/components/ui/sheet'

defineProps<{title: string}>()

defineEmits<{close: []}>()
</script>
