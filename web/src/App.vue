<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from "vue";
import DiagramView from "./DiagramView.vue";
import Details from "./Details.vue";
import Rest from "./Rest.vue";
import { build } from "./diagram.ts";
import { parse, problems, type Node, type Scan } from "./scan.ts";

const maxSize = 64 << 20; // as in internal/cli/ui.go

const scan = shallowRef<Scan>();
const selected = shallowRef<Node>();
const rest = ref(false);
const error = ref("");
const waiting = ref(true);
const over = ref(false);
const picker = ref<HTMLInputElement>();

const diagram = computed(() => scan.value && build(scan.value));
const serious = computed(() => (scan.value ? problems(scan.value).filter((p) => p.serious).length : 0));
const when = computed(() => {
  const d = new Date(scan.value?.scan.started_at ?? "");
  return isNaN(d.getTime()) ? "" : new Intl.DateTimeFormat(undefined, { dateStyle: "medium", timeStyle: "short" }).format(d);
});

function show(text: string) {
  try {
    scan.value = parse(text);
    selected.value = undefined;
    error.value = "";
    document.title = `${scan.value.host.name}, boxray`;
  } catch (e) {
    error.value = (e as Error).message;
  }
}

async function open(file?: File) {
  over.value = false;
  if (!file) return;
  if (file.size > maxSize) error.value = "This file is too large to be a boxray result.";
  else show(await file.text());
}

onMounted(async () => {
  try {
    // Only boxray ui answers this. Elsewhere, a file is dropped on the page.
    const r = await fetch("scan.json");
    if (r.status === 200 && r.headers.get("Content-Type")?.includes("json")) show(await r.text());
  } catch {
    // opened from a disk
  }
  waiting.value = false;
});
</script>

<template>
  <div class="page" :class="{ over }" @dragover.prevent="over = true" @dragleave.self="over = false" @drop.prevent="open($event.dataTransfer?.files[0])">
    <input ref="picker" type="file" accept=".json,application/json" hidden @change="open(picker?.files?.[0]); picker!.value = ''" />

    <template v-if="scan && diagram">
      <header>
        <h1>{{ scan.host.name }}</h1>
        <p class="note">{{ when }}</p>
        <span class="space" />
        <button class="button" @click="rest = true">
          <template v-if="serious"><strong class="bad">{{ serious }} to look at</strong>, </template>{{ diagram.hidden.length }} not drawn
        </button>
        <button class="button" @click="picker?.click()">Open another scan</button>
      </header>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <DiagramView :diagram="diagram" @select="selected = $event" />
      <Rest :scan="scan" :hidden="diagram.hidden" :open="rest" @close="rest = false" @select="rest = false; selected = $event" />
      <Details :scan="scan" :node="selected" @select="selected = $event" />
    </template>

    <main v-else-if="!waiting" class="empty">
      <h1>Drop a boxray scan here</h1>
      <p class="note">The file stays on this computer: the page reads it and sends it nowhere.</p>
      <button class="button" @click="picker?.click()">Choose a file</button>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p class="note">No scan yet? Make one with <code>boxray scan --host my-server -o scan.json</code></p>
    </main>
  </div>
</template>

<style scoped>
.page { display: flex; flex-direction: column; height: 100dvh; }
.page.over { outline: 4px dashed #3b82f6; outline-offset: -8px; }
header { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 0.75rem; padding: 0.75rem 1.25rem; border-bottom: 1px solid var(--edge); background: var(--card); }
h1 { font-size: 1.375rem; overflow-wrap: anywhere; }
.space { flex: 1; }
.bad { color: var(--bad); font-weight: 600; }
.error { margin: 0.75rem 1.25rem; padding: 0.6rem 0.9rem; border: 1px solid var(--bad); border-radius: 8px; color: var(--bad); }
.empty { display: grid; justify-items: center; align-content: center; gap: 1rem; flex: 1; padding: 1.5rem; text-align: center; }
.empty h1 { font-size: 2rem; }
.empty .error { margin: 0; }
</style>
