<script setup lang="ts">
import { computed } from "vue";
import Panel from "./Panel.vue";
import { confidenceName, kindName, linkName, shortName, words, type Edge, type Node, type Scan } from "./scan.ts";

const props = defineProps<{ scan: Scan; node?: Node }>();
defineEmits<{ select: [node?: Node] }>();

const facts = computed(() => {
  const n = props.node;
  if (!n) return [];
  const parent = n.parent ? (props.scan.nodes.get(n.parent)?.name ?? n.parent) : "";
  const all: [string, string][] = [
    ["State", n.state ?? ""],
    ["Project", parent],
    ["Listens on", n.listens.map((l) => `${l.address.includes(":") ? `[${l.address}]` : l.address}:${l.port} ${l.protocol}`).join(", ")],
    ...Object.entries(n.attributes).map(([k, v]): [string, string] => [words(k), String(v)]),
  ];
  return all.filter(([, v]) => v);
});

const links = computed(() => {
  const id = props.node?.id ?? "";
  const group = (edges: Edge[] = [], backward: boolean) =>
    [...Map.groupBy(edges, (e) => e.kind)].map(([kind, es]) => ({
      name: linkName(kind, backward),
      links: es.map((edge) => ({ edge, other: props.scan.nodes.get(backward ? edge.from : edge.to)! })),
    }));
  return [...group(props.scan.out.get(id), false), ...group(props.scan.in.get(id), true)];
});

// Text of the scan never becomes a link as it is.
const site = computed(() => (props.node?.kind === "domain" && /^[a-z0-9-]+(\.[a-z0-9-]+)+$/i.test(props.node.name) ? `https://${props.node.name}/` : ""));
</script>

<template>
  <Panel :open="!!node" :title="node ? shortName(node) : ''" @close="$emit('select')">
    <template v-if="node">
      <p class="note kind">{{ kindName(node.kind) }}</p>
      <p v-if="site"><a :href="site" target="_blank" rel="noreferrer noopener">Open {{ site }}</a></p>
      <dl v-if="facts.length">
        <div v-for="[name, value] in facts" :key="name"><dt class="note">{{ name }}</dt><dd>{{ value }}</dd></div>
      </dl>
      <section v-for="g in links" :key="g.name">
        <h3>{{ g.name }}</h3>
        <ul>
          <li v-for="l in g.links" :key="l.edge.id">
            <button class="text" @click="$emit('select', l.other)">{{ shortName(l.other) }}</button>
            <p class="note why">
              {{ words(confidenceName(l.edge.confidence)) }}<template v-if="l.edge.evidence.length">: {{ l.edge.evidence.map((e) => `${e.detail} (${e.collector})`).join(", ") }}</template>
            </p>
          </li>
        </ul>
      </section>
    </template>
  </Panel>
</template>

<style scoped>
.kind { margin-top: -1rem; }
dl { display: grid; gap: 0.5rem; }
dl div { display: grid; grid-template-columns: 6rem 1fr; gap: 0.75rem; }
dd, a, .why { overflow-wrap: anywhere; }
li { margin-top: 0.6rem; }
.why { font-size: 0.9rem; }
</style>
