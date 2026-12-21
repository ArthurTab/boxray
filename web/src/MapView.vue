<script setup lang="ts">
import { computed, ref } from "vue";
import { kindName, layout, linkName, shortName, type Node, type Scan } from "./scan.ts";

const props = defineProps<{ scan: Scan }>();
defineEmits<{ select: [node: Node] }>();

const width = 228; // of a node
const column = 265;
const row = 46;
const margin = 28;

const placed = computed(() => [...layout(props.scan).values()].map((p) => ({ ...p, x: margin + p.column * column, y: margin + p.row * row })));
const size = computed(() => ({
  width: Math.max(0, ...placed.value.map((p) => p.x)) + width + margin,
  height: Math.max(0, ...placed.value.map((p) => p.y)) + row + margin - 10,
}));
const lines = computed(() => {
  const at = new Map(placed.value.map((p) => [p.node.id, p]));
  return props.scan.edges.map((edge) => {
    const from = at.get(edge.from)!;
    const to = at.get(edge.to)!;
    const [x1, y1, x2, y2] = [from.x + width, from.y + 17, to.x, to.y + 17];
    const bend = Math.max(20, Math.abs(x2 - x1) / 2);
    return { edge, d: `M${x1} ${y1} C${x1 + bend} ${y1} ${x2 - bend} ${y2} ${x2} ${y2}` };
  });
});

const focus = ref<string>();
const near = computed(() => {
  const id = focus.value;
  if (!id) return undefined;
  return new Set([id, ...(props.scan.out.get(id) ?? []).map((e) => e.to), ...(props.scan.in.get(id) ?? []).map((e) => e.from)]);
});

const alone = computed(() => {
  const linked = new Set(placed.value.map((p) => p.node.id));
  const parents = new Set([...props.scan.nodes.values()].map((n) => n.parent));
  return [...Map.groupBy([...props.scan.nodes.values()].filter((n) => !linked.has(n.id) && !parents.has(n.id)), (n) => n.kind)];
});
</script>

<template>
  <template v-if="placed.length">
    <p class="note">Requests go from left to right. Point at something to see only its links, select it for the details.</p>
    <div class="film frame" tabindex="0" role="group" aria-label="Map of the links">
      <div class="map" :class="{ focused: near }" :style="{ width: `${size.width}px`, height: `${size.height}px` }">
        <svg :width="size.width" :height="size.height" aria-hidden="true">
          <path v-for="l in lines" :key="l.edge.id" :d="l.d" :class="[l.edge.confidence, { near: focus === l.edge.from || focus === l.edge.to }]" />
        </svg>
        <button
          v-for="p in placed"
          :key="p.node.id"
          class="bone"
          :class="{ dense: p.node.attributes.datastore, domain: p.node.kind === 'domain', near: near?.has(p.node.id) }"
          :style="{ left: `${p.x}px`, top: `${p.y}px`, width: `${width}px` }"
          :title="`${kindName(p.node.kind)} ${p.node.name}`"
          :aria-description="(scan.out.get(p.node.id) ?? []).map((e) => `${linkName(e.kind)} ${scan.nodes.get(e.to)!.name}`).join(', ')"
          @mouseenter="focus = p.node.id"
          @mouseleave="focus = undefined"
          @focus="focus = p.node.id"
          @blur="focus = undefined"
          @click="$emit('select', p.node)"
        >
          {{ shortName(p.node) }}
        </button>
      </div>
    </div>
  </template>
  <p v-else class="note">No link was found between the programs of this machine.</p>

  <section v-if="alone.length">
    <h2>Linked to nothing</h2>
    <p class="note">
      A link between two programs only shows if it is in a configuration or was in use during the scan. Scanning with <code>--sample 30s</code> finds more.
    </p>
    <div class="alone">
      <div v-for="[kind, nodes] in alone" :key="kind">
        <h3>{{ kindName(kind, true) }}</h3>
        <ul>
          <li v-for="n in nodes" :key="n.id">
            <button class="plain" @click="$emit('select', n)">{{ shortName(n) }}</button>
            <span v-if="n.attributes.schedule" class="when">{{ n.attributes.schedule }}</span>
          </li>
        </ul>
      </div>
    </div>
  </section>
</template>

<style scoped>
.frame { margin-top: 0.75rem; overflow: auto; max-height: 85vh; }
.map { position: relative; }
svg { position: absolute; inset: 0; }
path { fill: none; stroke: var(--film-line); stroke-width: 1.5; opacity: 0.75; }
path.inferred { stroke-dasharray: 5 4; }
.focused path:not(.near) { opacity: 0.12; }
path.near { stroke: var(--bone); stroke-width: 2.5; opacity: 1; }
.bone { position: absolute; height: 34px; padding: 0 0.6rem; font-size: 0.9375rem; background-color: #2a4d63; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.bone:hover { background-color: #3f6379; }
.bone.dense { background-color: var(--bone); }
.bone.domain { border-color: transparent; background: none; font-weight: 600; text-align: end; }
.focused .bone:not(.near) { opacity: 0.3; }
section { margin-top: 2.5rem; }
.alone { display: grid; grid-template-columns: repeat(auto-fill, minmax(15rem, 1fr)); gap: 1.5rem 2rem; margin-top: 1rem; }
.when { margin-inline-start: 0.5rem; color: var(--faded); }
</style>
