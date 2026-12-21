<script setup lang="ts">
import { computed, useTemplateRef, watch } from "vue";
import { confidenceName, kindName, linkName, shortName, words, type Edge, type Node, type Scan } from "./scan.ts";

const props = defineProps<{ scan: Scan; node?: Node }>();
const emit = defineEmits<{ select: [node?: Node] }>();
const dialog = useTemplateRef("dialog");

watch(
  () => props.node,
  (node) => {
    if (!node) dialog.value?.close();
    else if (!dialog.value?.open) dialog.value?.showModal();
  },
  { flush: "post" },
);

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
  <!-- A click on the dialog itself is one outside its content. -->
  <dialog ref="dialog" aria-labelledby="details-name" @close="emit('select')" @click.self="dialog?.close()">
    <div v-if="node" class="content">
      <button class="close" @click="dialog?.close()">Close</button>
      <h2 id="details-name">{{ shortName(node) }}</h2>
      <p class="note">{{ kindName(node.kind) }}</p>
      <p v-if="site"><a :href="site" target="_blank" rel="noreferrer noopener">Open {{ site }}</a></p>
      <dl v-if="facts.length">
        <div v-for="[name, value] in facts" :key="name"><dt>{{ name }}</dt><dd>{{ value }}</dd></div>
      </dl>
      <section v-for="g in links" :key="g.name">
        <h3>{{ g.name }}</h3>
        <ul>
          <li v-for="l in g.links" :key="l.edge.id">
            <button class="plain" @click="emit('select', l.other)">{{ shortName(l.other) }}</button>
            <p class="note">
              {{ words(confidenceName(l.edge.confidence)) }}<template v-if="l.edge.evidence.length">: {{ l.edge.evidence.map((e) => `${e.detail} (${e.collector})`).join(", ") }}</template>
            </p>
          </li>
        </ul>
      </section>
    </div>
  </dialog>
</template>

<style scoped>
dialog { width: min(28rem, 100vw); height: 100dvh; max-width: none; max-height: none; margin: 0 0 0 auto; padding: 0; border: 0; background: var(--sheet); color: var(--ink); overscroll-behavior: contain; }
dialog::backdrop { background: rgb(14 39 54 / 0.45); }
.content { display: grid; gap: 1rem; align-content: start; min-height: 100%; padding: 1.5rem; }
.close { justify-self: end; padding: 0.3rem 0.8rem; border: 1px solid var(--faded); border-radius: 6px; background: none; }
h2 { font-size: 1.75rem; overflow-wrap: anywhere; }
h2 + .note { margin-top: -0.75rem; }
dl { display: grid; gap: 0.5rem; }
dl div { display: grid; grid-template-columns: 6.5rem 1fr; gap: 0.75rem; }
dt { color: var(--faded); }
dd, a { overflow-wrap: anywhere; }
section li { margin-top: 0.4rem; }
section .note { font-size: 0.95rem; }
@media (prefers-reduced-motion: no-preference) {
  dialog[open] { animation: slide 0.18s ease-out; }
  @keyframes slide { from { translate: 2rem 0; opacity: 0; } }
}
</style>
