<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef, useTemplateRef, watch } from "vue";
import { downstream, place, portText, type Diagram, type Placed } from "./diagram.ts";
import { icon } from "./icons.ts";
import { kindName, type Node } from "./scan.ts";

const props = defineProps<{ diagram: Diagram }>();
const emit = defineEmits<{ select: [node: Node] }>();

const placed = shallowRef<Placed>();
const failed = ref(false);
const frame = useTemplateRef("frame");

// One hue for each frame, so that a line tells where it goes.
const hues = [255, 155, 305, 45, 200, 350, 100, 280];
const hue = computed(() => new Map(props.diagram.groups.filter((g) => g.id !== "services").map((g, i) => [g.id, hues[i % hues.length]!])));
const colorOf = (group: string) => (hue.value.has(group) ? { "--c": `oklch(var(--l) 0.13 ${hue.value.get(group)})` } : undefined);
const lineColor = (to: string, from: string) => colorOf(props.diagram.cards.get(to)!.group) ?? colorOf(props.diagram.cards.get(from)!.group);

watch(
  () => props.diagram,
  async (diagram) => {
    await document.fonts.load("600 15px 'Instrument Sans Variable'").catch(() => {});
    const pen = document.createElement("canvas").getContext("2d")!;
    const fonts = { title: "600 15px 'Instrument Sans Variable', system-ui", small: "400 13px 'Instrument Sans Variable', system-ui" };
    try {
      const result = await place(diagram, (text, font) => {
        pen.font = fonts[font];
        return pen.measureText(text).width;
      });
      if (diagram !== props.diagram) return; // another file was opened meanwhile
      placed.value = result;
      await nextTick();
      fit();
    } catch (e) {
      console.error(e);
      failed.value = true;
    }
  },
  { immediate: true },
);

// Moving around

const view = ref({ x: 0, y: 0, zoom: 1 });
const limit = (z: number) => Math.min(2, Math.max(0.15, z));

function fit() {
  const el = frame.value;
  const p = placed.value;
  if (!el || !p) return;
  // On a small screen, a readable part is better than all of it in tiny letters.
  const zoom = Math.max(0.55, Math.min(1.15, (el.clientWidth - 48) / p.width, (el.clientHeight - 48) / p.height));
  view.value = { zoom, x: Math.max(24, (el.clientWidth - p.width * zoom) / 2), y: Math.max(24, (el.clientHeight - p.height * zoom) / 2) };
}

function zoomAt(factor: number, x = frame.value!.clientWidth / 2, y = frame.value!.clientHeight / 2) {
  const v = view.value;
  const zoom = limit(v.zoom * factor);
  view.value = { zoom, x: x - ((x - v.x) * zoom) / v.zoom, y: y - ((y - v.y) * zoom) / v.zoom };
}

function wheel(e: WheelEvent) {
  if (e.ctrlKey || e.metaKey) {
    const box = frame.value!.getBoundingClientRect();
    zoomAt(Math.exp(-e.deltaY * 0.01), e.clientX - box.x, e.clientY - box.y);
  } else {
    view.value = { ...view.value, x: view.value.x - e.deltaX, y: view.value.y - e.deltaY };
  }
}

let dragged = false; // the click that ends a drag selects nothing
function press(down: PointerEvent) {
  if (down.button !== 0) return;
  const start = { ...view.value };
  dragged = false;
  const move = (e: PointerEvent) => {
    const [dx, dy] = [e.clientX - down.clientX, e.clientY - down.clientY];
    if (Math.hypot(dx, dy) > 4) dragged = true;
    if (dragged) view.value = { ...start, x: start.x + dx, y: start.y + dy };
  };
  const end = () => {
    removeEventListener("pointermove", move);
    removeEventListener("pointerup", end);
    removeEventListener("pointercancel", end);
  };
  addEventListener("pointermove", move);
  addEventListener("pointerup", end);
  addEventListener("pointercancel", end);
}
const select = (node: Node) => dragged || emit("select", node);

/** The keyboard can reach a card that is out of sight. */
function reveal(id: string) {
  const el = frame.value!;
  const b = placed.value!.boxes.get(id)!;
  const v = view.value;
  const inside = (at: number, size: number, room: number) => at >= 0 && at + size <= room;
  if (inside(v.x + b.x * v.zoom, b.width * v.zoom, el.clientWidth) && inside(v.y + b.y * v.zoom, b.height * v.zoom, el.clientHeight)) return;
  view.value = { ...v, x: el.clientWidth / 2 - (b.x + b.width / 2) * v.zoom, y: el.clientHeight / 2 - (b.y + b.height / 2) * v.zoom };
}
function focusOn(e: FocusEvent, id: string, site?: string) {
  pointed.value = { id, site };
  if (!(e.currentTarget as HTMLElement).matches(":focus-visible")) return;
  frame.value!.scrollTo(0, 0); // where the browser went by itself
  reveal(id);
}

const observer = new ResizeObserver(() => fit());
onMounted(() => observer.observe(frame.value!));
onBeforeUnmount(() => observer.disconnect());

// Pointing

const pointed = ref<{ id: string; site?: string }>();
const lit = computed(() => {
  const p = pointed.value;
  if (!p) return undefined;
  const found = downstream(props.diagram, p.id, p.site);
  if (!p.site) {
    for (const l of props.diagram.lines) {
      if (l.to !== p.id) continue;
      found.lines.add(l.id);
      found.cards.add(l.from);
    }
  }
  return found;
});

const box = (id: string) => {
  const b = placed.value!.boxes.get(id)!;
  return { left: `${b.x}px`, top: `${b.y}px`, width: `${b.width}px`, height: `${b.height}px` };
};
</script>

<template>
  <main ref="frame" class="frame" aria-label="Diagram of the machine" @wheel.prevent="wheel" @pointerdown="press">
    <p v-if="failed" class="message">The diagram could not be drawn.</p>
    <p v-else-if="diagram.cards.size === 0" class="message">Nothing linked was found on this machine.</p>
    <div
      v-if="placed"
      class="sheet"
      :class="{ pointing: lit }"
      :style="{ width: `${placed.width}px`, height: `${placed.height}px`, transform: `translate(${view.x}px, ${view.y}px) scale(${view.zoom})` }"
    >
      <div v-for="g in diagram.groups" :key="g.id" class="group" :style="{ ...box(g.id), ...colorOf(g.id) }">
        <h2>{{ g.title }}</h2>
      </div>
      <svg :width="placed.width" :height="placed.height" aria-hidden="true">
        <g v-for="l in diagram.lines" :key="l.id" :class="{ lit: lit?.lines.has(l.id) }" :style="lineColor(l.to, l.from)">
          <path class="line" :d="placed.paths.get(l.id)" />
        </g>
      </svg>
      <article
        v-for="[id, c] in diagram.cards"
        :key="id"
        class="card"
        :class="{ lit: lit?.cards.has(id), bad: c.trouble, idle: c.idle }"
        :style="{ ...box(id), ...colorOf(c.group) }"
      >
        <button
          class="main"
          :title="`${kindName(c.node.kind)} ${c.node.name}`"
          @mouseenter="pointed = { id }"
          @mouseleave="pointed = undefined"
          @focus="focusOn($event, id)"
          @blur="pointed = undefined"
          @click="select(c.node)"
        >
          <span class="icon"><svg viewBox="0 0 24 24" width="20" height="20" aria-hidden="true"><path :d="icon(c.node).path" :fill="icon(c.node).color" /></svg></span>
          <span class="texts">
            <span class="title">{{ c.title }}</span>
            <span v-if="c.trouble" class="small trouble">{{ c.node.state === "failed" ? "Failed" : "Keeps stopping" }}</span>
            <span v-else-if="c.idle" class="small">{{ c.node.state }}</span>
            <span v-else-if="c.ports.length" class="small">
              <span v-for="p in portText(c).ports" :key="p.text" :class="{ open: p.open }" :title="p.open ? 'Other machines can reach this port, unless a firewall stops them' : 'Only from the machine itself'">{{ p.text }}</span>
              <span v-if="portText(c).more">{{ portText(c).more }}</span>
            </span>
          </span>
        </button>
        <ul v-if="c.sites.length">
          <li v-for="s in c.sites" :key="s.id">
            <button
              class="site"
              @mouseenter="pointed = { id, site: s.id }"
              @mouseleave="pointed = undefined"
              @focus="focusOn($event, id, s.id)"
              @blur="pointed = undefined"
              @click="select(s)"
            >
              {{ s.name }}
            </button>
          </li>
        </ul>
      </article>
    </div>
    <div class="tools" @pointerdown.stop>
      <p class="legend"><span class="open">1234</span> port open to other machines</p>
      <button class="button" aria-label="Zoom out" @click="zoomAt(1 / 1.25)">−</button>
      <button class="button" aria-label="Zoom in" @click="zoomAt(1.25)">+</button>
      <button class="button" @click="fit()">Fit</button>
    </div>
  </main>
</template>

<style scoped>
.frame {
  --l: light-dark(0.55, 0.72);
  position: relative; flex: 1; min-height: 0; overflow: hidden; cursor: grab; touch-action: none; user-select: none;
  background: radial-gradient(var(--dot) 1px, transparent 1.5px) 0 0 / 22px 22px;
}
.frame:active { cursor: grabbing; }
.message { padding: 2rem; color: var(--faded); }
.sheet { position: absolute; transform-origin: 0 0; --c: var(--faded); }
.sheet > svg { position: absolute; inset: 0; overflow: visible; pointer-events: none; }

.group { position: absolute; border: 1.5px solid color-mix(in oklab, var(--c) 45%, transparent); border-radius: 18px; background: color-mix(in oklab, var(--c) 8%, var(--back)); }
.group h2 { padding: 13px 18px; font-size: 15px; color: color-mix(in oklab, var(--c) 75%, var(--ink)); }

.line { fill: none; stroke: var(--c); stroke-width: 2; stroke-linecap: round; transition: opacity 0.12s; }
.pointing g:not(.lit) .line { opacity: 0.12; }
.pointing .lit .line { stroke-width: 3; }

.card { position: absolute; display: flex; flex-direction: column; border: 1.5px solid var(--edge); border-radius: 12px; background: var(--card); transition: opacity 0.12s; }
.card.idle { border-style: dashed; }
.card.bad { border-color: var(--bad); }
.pointing .card:not(.lit) { opacity: 0.3; }
.pointing .card.lit { border-color: var(--c); }
.main { display: flex; flex: none; align-items: center; gap: 10px; width: 100%; height: 53px; padding: 0 12px 0 9px; border: 0; border-radius: 11px; background: none; text-align: start; cursor: pointer; }
.main:hover, .site:hover { background: color-mix(in oklab, var(--ink) 6%, transparent); }
.icon { display: grid; flex: none; place-items: center; width: 34px; height: 34px; border-radius: 8px; background: light-dark(#f1f3f6, #f4f5f7); }
.texts { display: grid; min-width: 0; line-height: 1.3; }
.title { font-size: 15px; font-weight: 600; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.small { display: flex; gap: 8px; font-size: 13px; color: var(--faded); white-space: nowrap; }
.open { color: var(--open); font-weight: 600; }
.trouble { color: var(--bad); font-weight: 600; }
.card ul { padding: 0 4px; border-top: 1px solid var(--edge); }
.site { width: 100%; height: 28px; margin: 1px 0; padding: 0 9px; border: 0; border-radius: 7px; background: none; font-size: 13px; text-align: end; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }

.tools { position: absolute; right: 1rem; bottom: 1rem; display: flex; align-items: center; gap: 0.4rem; cursor: default; }
.legend { margin-inline-end: 0.6rem; font-size: 0.875rem; color: var(--faded); }
@media (max-width: 40rem) { .legend { display: none; } }
</style>
