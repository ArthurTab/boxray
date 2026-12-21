<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from "vue";
import Details from "./Details.vue";
import MapView from "./MapView.vue";
import PortsView from "./PortsView.vue";
import ProblemsView from "./ProblemsView.vue";
import SitesView from "./SitesView.vue";
import { parse, ports, problems, sites, type Node, type Scan } from "./scan.ts";

const maxSize = 64 << 20; // as in internal/cli/ui.go

const scan = shallowRef<Scan>();
const selected = shallowRef<Node>();
const error = ref("");
const waiting = ref(true);
const over = ref(false);
const picker = ref<HTMLInputElement>();

const view = ref("sites");
const readHash = () => (view.value = location.hash.slice(1) || "sites");
const views = computed(() => {
  const s = scan.value;
  if (!s) return [];
  const serious = problems(s).filter((p) => p.serious).length;
  return [
    { id: "sites", name: "Sites", count: sites(s).reduce((n, x) => n + x.domains.length, 0), component: SitesView },
    { id: "ports", name: "Ports", count: ports(s).length, component: PortsView },
    { id: "map", name: "Map", component: MapView },
    { id: "problems", name: "Problems", count: serious, component: ProblemsView },
  ];
});
const current = computed(() => views.value.find((v) => v.id === view.value) ?? views.value[0]);

const when = computed(() => {
  const d = new Date(scan.value?.scan.started_at ?? "");
  return isNaN(d.getTime()) ? "" : new Intl.DateTimeFormat(undefined, { dateStyle: "long", timeStyle: "short" }).format(d);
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
  readHash();
  addEventListener("hashchange", readHash);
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

    <template v-if="scan && current">
      <header>
        <div>
          <h1>{{ scan.host.name }}</h1>
          <p class="note">{{ [scan.host.os, scan.host.arch, when && `scanned on ${when}`].filter(Boolean).join(", ") }}</p>
        </div>
        <button class="open" @click="picker?.click()">Open another scan</button>
      </header>
      <nav aria-label="Views">
        <a v-for="v in views" :key="v.id" :href="`#${v.id}`" :aria-current="v === current ? 'page' : undefined">
          {{ v.name }} <span v-if="v.count" class="count">{{ v.count }}</span>
        </a>
      </nav>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <main><component :is="current.component" :scan="scan" @select="selected = $event" /></main>
      <Details :scan="scan" :node="selected" @select="selected = $event" />
    </template>

    <main v-else-if="!waiting" class="empty film">
      <h1>Drop a boxray scan here</h1>
      <p>The file stays on this computer: the page reads it and sends it nowhere.</p>
      <button class="bone dense" @click="picker?.click()">Choose a file</button>
      <p v-if="error" class="error" role="alert">{{ error }}</p>
      <p>No scan yet? Make one with <code>boxray scan --host my-server -o scan.json</code></p>
    </main>
  </div>
</template>

<style scoped>
.page { max-width: 90rem; min-height: 100vh; margin: auto; padding: clamp(1rem, 3vw, 2.5rem); }
.page.over { outline: 4px dashed var(--film); outline-offset: -12px; }
header { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: start; gap: 1rem; }
h1 { font-size: clamp(2.25rem, 5vw, 3.5rem); line-height: 1; letter-spacing: -0.01em; overflow-wrap: anywhere; }
header .note { margin-top: 0.4rem; }
.open { padding: 0.4rem 0.9rem; border: 1px solid var(--faded); border-radius: 6px; background: var(--sheet); }
.open:hover { background: #fff; }
nav { display: flex; flex-wrap: wrap; gap: 0.25rem 1.75rem; margin: 1.75rem 0 1.5rem; font-size: 1.25rem; }
nav a { padding: 0.25rem 0; border-bottom: 3px solid transparent; text-decoration: none; color: var(--faded); }
nav a:hover { color: var(--ink); }
nav a[aria-current] { border-color: var(--film); color: var(--ink); font-weight: 600; }
.count { font-size: 1rem; font-weight: 400; color: var(--faded); }
.error { margin: 0 0 1rem; padding: 0.6rem 0.9rem; border-radius: 6px; background: #fbe3d7; color: #7c2500; }
.empty { display: grid; justify-items: start; align-content: center; gap: 1rem; min-height: 80vh; padding: clamp(1.5rem, 8vw, 7rem); }
.empty p { max-width: 60ch; }
.empty .error { margin: 0; }
</style>
