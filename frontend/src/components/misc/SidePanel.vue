<template>
	<!-- A click on the dialog itself is one outside its content. -->
	<dialog
		ref="dialog"
		:aria-label="title"
		@close="$emit('close')"
		@click.self="dialog?.close()"
	>
		<div class="content">
			<header>
				<h2>{{ title }}</h2>
				<BaseButton @click="dialog?.close()">
					{{ $t('misc.close') }}
				</BaseButton>
			</header>
			<slot />
		</div>
	</dialog>
</template>

<script setup lang="ts">
import {onMounted, useTemplateRef} from 'vue'

import BaseButton from '@/components/base/BaseButton.vue'

defineProps<{title: string}>()

defineEmits<{close: []}>()

const dialog = useTemplateRef('dialog')
onMounted(() => dialog.value?.showModal())
</script>

<style scoped>
dialog {
	inline-size: min(27rem, 100vw);
	block-size: 100dvh;
	max-inline-size: none;
	max-block-size: none;
	margin: 0;
	margin-inline-start: auto;
	padding: 0;
	border: 0;
	background: var(--surface);
	color: var(--text);
	overscroll-behavior: contain;

	&::backdrop {
		background: rgb(0 0 0 / 0.25);
	}
}

.content {
	display: grid;
	gap: 1.25rem;
	align-content: start;
	min-block-size: 100%;
	padding: 1.25rem;
}

header {
	display: flex;
	justify-content: space-between;
	align-items: start;
	gap: 1rem;
}

h2 {
	font-size: 1.375rem;
	overflow-wrap: anywhere;
}

@media (prefers-reduced-motion: no-preference) {
	dialog[open] {
		animation: slide 0.16s ease-out;
	}

	@keyframes slide {
		from {
			translate: 1.5rem 0;
			opacity: 0;
		}
	}
}
</style>
