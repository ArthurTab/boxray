<script setup lang="ts">
import { onMounted, useTemplateRef, watch } from "vue";

const props = defineProps<{ open: boolean; title: string }>();
defineEmits<{ close: [] }>();
const dialog = useTemplateRef("dialog");
const sync = () => {
  if (!props.open) dialog.value?.close();
  else if (!dialog.value?.open) dialog.value?.showModal();
};
watch(() => props.open, sync, { flush: "post" });
onMounted(sync);
</script>

<template>
  <!-- A click on the dialog itself is one outside its content. -->
  <dialog ref="dialog" :aria-label="title" @close="$emit('close')" @click.self="dialog?.close()">
    <div class="content">
      <header>
        <h2>{{ title }}</h2>
        <button class="button" @click="dialog?.close()">Close</button>
      </header>
      <slot />
    </div>
  </dialog>
</template>

<style scoped>
dialog { width: min(27rem, 100vw); height: 100dvh; max-width: none; max-height: none; margin: 0 0 0 auto; padding: 0; border: 0; background: var(--card); color: var(--ink); overscroll-behavior: contain; }
dialog::backdrop { background: rgb(0 0 0 / 0.25); }
.content { display: grid; gap: 1.25rem; align-content: start; min-height: 100%; padding: 1.25rem; }
header { display: flex; justify-content: space-between; align-items: start; gap: 1rem; }
h2 { font-size: 1.375rem; overflow-wrap: anywhere; }
@media (prefers-reduced-motion: no-preference) {
  dialog[open] { animation: slide 0.16s ease-out; }
  @keyframes slide { from { translate: 1.5rem 0; opacity: 0; } }
}
</style>
