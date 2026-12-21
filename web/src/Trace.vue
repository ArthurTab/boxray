<script setup lang="ts">
import { confidenceName, linkName, shortName, type Node, type Step } from "./scan.ts";

defineProps<{ steps: Step[] }>();
defineEmits<{ select: [node: Node] }>();
</script>

<template>
  <ul class="steps">
    <li v-for="s in steps" :key="s.edge.id" :class="s.edge.confidence">
      <button
        class="bone"
        :class="{ dense: s.node.attributes.datastore }"
        :title="`${linkName(s.edge.kind, true)} the previous one, ${confidenceName(s.edge.confidence)}`"
        @click="$emit('select', s.node)"
      >
        {{ shortName(s.node) }}
      </button>
      <Trace v-if="s.next.length" :steps="s.next" @select="$emit('select', $event)" />
    </li>
  </ul>
</template>

<style scoped>
/* Each step draws the line that comes to it, and its part of the common trunk. */
.steps { display: grid; align-content: center; }
li { --line: 2px solid var(--film-line); position: relative; display: flex; align-items: center; padding: 0.3rem 0 0.3rem 2.75rem; }
li.inferred { --line: 2px dashed var(--film-line); }
li::before { content: ""; position: absolute; left: 1rem; width: 1.75rem; top: 50%; border-top: var(--line); }
li::after { content: ""; position: absolute; left: 1rem; top: 0; bottom: 0; border-left: 2px solid var(--film-line); }
li:first-child::after { top: 50%; }
li:last-child::after { bottom: 50%; }
li > .steps { position: relative; }
li > .steps::before { content: ""; position: absolute; left: 0; width: 1rem; top: 50%; border-top: 2px solid var(--film-line); }
li:has(> .steps > .inferred:only-child) > .steps::before { border-top-style: dashed; }
.bone { flex: none; max-width: 20rem; overflow-wrap: anywhere; }

@media (max-width: 48rem) {
  li { display: block; padding-left: 1.5rem; }
  li::before { left: 0.25rem; width: 1.25rem; top: 1.25rem; }
  li::after { left: 0.25rem; }
  li:first-child::after { top: 0; }
  li:last-child::after { bottom: auto; height: 1.25rem; }
  li > .steps::before { display: none; }
}
</style>
