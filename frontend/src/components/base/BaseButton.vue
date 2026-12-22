<template>
	<button
		type="button"
		class="base-button"
		:class="variant"
	>
		<slot />
	</button>
</template>

<script setup lang="ts">
withDefaults(defineProps<{
	/** "text" looks like a word of the text around it. */
	variant?: 'outlined' | 'text'
}>(), {
	variant: 'outlined',
})
</script>

<style scoped>
.outlined {
	padding: 0.4rem 0.8rem;
	border: 1px solid var(--border);
	border-radius: 8px;
	background: var(--surface);

	&:hover {
		border-color: var(--text-light);
	}
}

.text {
	padding: 0;
	border: 0;
	background: none;
	text-align: start;
	font-weight: 600;
	overflow-wrap: anywhere;

	&:hover {
		text-decoration: underline;
	}
}
</style>
