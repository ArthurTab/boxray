<script setup lang="ts">
import { computed } from "vue";
import { problems, shortName, type Node, type Scan } from "./scan.ts";

const props = defineProps<{ scan: Scan }>();
defineEmits<{ select: [node: Node] }>();
const groups = computed(() => {
  const all = problems(props.scan);
  return [
    { title: "To look at", serious: true, problems: all.filter((p) => p.serious) },
    { title: "Good to know", serious: false, problems: all.filter((p) => !p.serious) },
  ].filter((g) => g.problems.length);
});
</script>

<template>
  <p v-if="!groups.some((g) => g.serious)" class="note">Nothing is broken, and boxray could read all that it looked for.</p>
  <section v-for="g in groups" :key="g.title" :class="{ serious: g.serious }">
    <h2>{{ g.title }}</h2>
    <ul>
      <li v-for="(p, i) in g.problems" :key="i">
        <template v-if="p.node"><button class="plain" @click="$emit('select', p.node)"><strong>{{ shortName(p.node) }}</strong></button>{{ " " }}</template>
        <strong v-if="p.source">{{ p.source }}: </strong>{{ p.text }}
      </li>
    </ul>
  </section>
</template>

<style scoped>
section { max-width: 60rem; margin-bottom: 2rem; }
ul { margin-top: 0.75rem; background: var(--sheet); }
li { padding: 0.7rem 1rem; overflow-wrap: anywhere; }
li + li { border-top: 1px solid #d5e1e7; }
.serious h2 { color: var(--marker); }
</style>
