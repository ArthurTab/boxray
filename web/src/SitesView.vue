<script setup lang="ts">
import { computed } from "vue";
import Trace from "./Trace.vue";
import { shortName, sites, type Node, type Scan } from "./scan.ts";

const props = defineProps<{ scan: Scan }>();
defineEmits<{ select: [node: Node] }>();
const found = computed(() => sites(props.scan));
const traced = computed(() => found.value.filter((s) => s.steps.some((p) => p.next.length > 0)));
const others = computed(() => found.value.filter((s) => !traced.value.includes(s)));
</script>

<template>
  <p v-if="found.length === 0" class="note">
    No site was found. boxray reads them from Caddy, nginx, Traefik, Apache and HAProxy: if one of them runs here, look at Problems.
  </p>
  <ul v-if="traced.length" class="film sites">
    <li v-for="s in traced" :key="s.domains[0]!.id">
      <div class="names">
        <button v-for="d in s.domains" :key="d.id" class="plain" @click="$emit('select', d)">{{ d.name }}</button>
      </div>
      <Trace class="trace" :steps="s.steps" @select="$emit('select', $event)" />
    </li>
  </ul>
  <p v-if="traced.length" class="note legend">
    A dashed line was deduced from a setting, the others are in a configuration or were seen working. Solid shapes are databases.
  </p>
  <section v-if="others.length">
    <h2>Answered by the proxy itself</h2>
    <p class="note">These lead to no program, for example because they redirect to another address or serve files.</p>
    <ul>
      <li v-for="s in others" :key="s.domains[0]!.id">
        <button class="plain" @click="$emit('select', s.domains[0]!)">{{ s.domains[0]!.name }}</button>
        <template v-if="s.steps.length"> by {{ s.steps.map((p) => shortName(p.node)).join(", ") }}</template>
      </li>
    </ul>
  </section>
</template>

<style scoped>
.sites > li { display: grid; grid-template-columns: minmax(12rem, 19rem) 1fr; align-items: center; padding: 1.25rem clamp(1rem, 2.5vw, 2rem); overflow-x: auto; }
.sites > li + li { border-top: 1px solid rgb(127 176 201 / 0.25); }
.names { display: grid; justify-items: start; gap: 0.15rem; font-size: 1.375rem; font-weight: 600; line-height: 1.2; }
.names .plain { text-decoration-color: transparent; }
.names .plain:hover { text-decoration-color: currentColor; }
.legend { margin-top: 0.75rem; }
section { margin-top: 2.5rem; }
section ul { margin-top: 0.75rem; }
@media (max-width: 48rem) {
  .sites > li { grid-template-columns: 1fr; gap: 0.5rem; }
}
</style>
