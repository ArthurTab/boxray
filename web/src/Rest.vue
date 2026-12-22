<script setup lang="ts">
import { computed } from "vue";
import Panel from "./Panel.vue";
import { kindName, problems, shortName, type Node, type Scan } from "./scan.ts";

const props = defineProps<{ scan: Scan; hidden: Node[]; open: boolean }>();
defineEmits<{ close: []; select: [node: Node] }>();
const found = computed(() => problems(props.scan));
const groups = computed(() => [...Map.groupBy(props.hidden, (n) => n.kind)]);
</script>

<template>
  <Panel :open="open" title="Outside the diagram" @close="$emit('close')">
    <section v-if="found.length">
      <h3>To know</h3>
      <ul>
        <li v-for="(p, i) in found" :key="i" :class="{ serious: p.serious }">
          <template v-if="p.node"><button class="text" @click="$emit('select', p.node)">{{ shortName(p.node) }}</button>{{ " " }}</template>
          <template v-if="p.source">{{ p.source }}: </template>{{ p.text }}
        </li>
      </ul>
    </section>
    <section v-for="[kind, nodes] in groups" :key="kind">
      <h3>{{ kindName(kind, true) }}</h3>
      <ul>
        <li v-for="n in nodes" :key="n.id">
          <button class="text" @click="$emit('select', n)">{{ shortName(n) }}</button>
          <span v-if="n.attributes.schedule" class="note schedule">{{ n.attributes.schedule }}</span>
        </li>
      </ul>
    </section>
  </Panel>
</template>

<style scoped>
li { margin-top: 0.4rem; overflow-wrap: anywhere; }
.serious { padding-inline-start: 0.7rem; border-inline-start: 3px solid var(--bad); }
.schedule { margin-inline-start: 0.6rem; }
</style>
